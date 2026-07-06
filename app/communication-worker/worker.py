"""Read-only AppFolio browser-cookie communication worker.

This process only performs HTTP GET. It polls PostgreSQL for manager-created runs,
stores raw evidence before normalized upserts, and never logs the cookie.
"""
from __future__ import annotations

import asyncio, hashlib, html, json, logging, os, re
from dataclasses import dataclass
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import urljoin

import aiohttp
from bs4 import BeautifulSoup
import psycopg
from psycopg.rows import dict_row

logging.basicConfig(level=os.getenv("LOG_LEVEL", "INFO"), format="%(levelname)s %(message)s")
log = logging.getLogger("appfolio-communications")

class SessionExpired(RuntimeError): pass
class ContractError(RuntimeError): pass

def parse_email_table(payload: dict, page: int) -> dict:
    headings = [x.get_text(" ", strip=True) for x in BeautifulSoup(payload.get("thead_row", ""), "html.parser").select("th")]
    records = []
    for row in payload.get("body_row_data", []):
        values=[]; attachment=False
        for cell in row.get("data", []):
            soup=BeautifulSoup(html.unescape(str(cell.get("value", ""))), "html.parser")
            attachment = attachment or bool(soup.select_one(".email-block--attachment-icon")); values.append(soup.get_text(" ",strip=True))
        fields=dict(zip(headings,values)); attrs={x.get("key"):x.get("value") for x in row.get("row_data_attributes",[]) if x.get("key")}; href=attrs.get("href","")
        match=re.search(r"/emails/(\d+)",href)
        records.append({"id":match.group(1) if match else None,"status":fields.get("Status"),"sent_at":fields.get("Sent At"),"to":fields.get("To"),"from":fields.get("From"),"subject":fields.get("Subject"),"has_attachment":attachment,"href":href})
    soup=BeautifulSoup(payload.get("pagination", ""),"html.parser"); last=page
    for link in soup.select("a.js-pagination-link[href]"):
        match=re.search(r"[?&]page=(\d+)",link["href"]); last=max(last,int(match.group(1))) if match else last
    return {"records":records,"last_page":last}

def parse_sms(payload: dict) -> list[dict]:
    if "messages" not in payload and "data" not in payload: raise ContractError("SMS response has no message list")
    source=payload.get("messages",payload.get("data"))
    if not isinstance(source,list): raise ContractError("SMS response has no message list")
    out=[]
    for item in source:
        attrs=item.get("attributes",item); message_id=str(item.get("id") or attrs.get("id") or "")
        if not message_id: continue
        out.append({"id":message_id,"body":attrs.get("body") or attrs.get("message"),"direction":attrs.get("direction"),"status":attrs.get("status"),"sent_at":attrs.get("sent_at") or attrs.get("created_at"),"from":attrs.get("from") or attrs.get("from_number"),"to":attrs.get("to") or attrs.get("to_number"),"thread_id":attrs.get("thread_uuid"),"media":attrs.get("media") or []})
    return out

def parse_email_detail(text: str) -> dict:
    try:
        payload=json.loads(text)
        if isinstance(payload,dict):
            return {"body":payload.get("body") or payload.get("message_body"),"direction":payload.get("direction"),"from":payload.get("from") or payload.get("sender"),"to":payload.get("to") or payload.get("recipients"),"media":payload.get("attachment_links") or payload.get("attachments") or []}
    except json.JSONDecodeError: pass
    soup=BeautifulSoup(text,"html.parser"); body=soup.select_one(".email-body, .message-body, [data-field='body']");media=[]
    for link in soup.select("a[href*='attachment'], a[href*='download']"):
        media.append({"url":link.get("href"),"filename":link.get("download") or link.get_text(" ",strip=True) or "attachment"})
    return {"body":body.get_text("\n",strip=True) if body else None,"media":media}

@dataclass
class Settings:
    database_url:str=os.environ.get("DATABASE_URL","")
    organization_id:str=os.environ.get("APP_ORGANIZATION_ID","00000000-0000-0000-0000-000000000001")
    domain:str=os.environ.get("APPFOLIO_DOMAIN","")
    cookie:str=os.environ.get("APPFOLIO_COOKIE","")
    raw_dir:Path=Path(os.environ.get("APPFOLIO_RAW_DIR","/data/raw"))
    attachment_dir:Path=Path(os.environ.get("APPFOLIO_ATTACHMENT_DIR","/data/attachments"))
    sms_live:bool=os.environ.get("APPFOLIO_SMS_CONTRACT_VALIDATED","").lower()=="true"
    max_attachment_bytes:int=int(os.environ.get("APPFOLIO_MAX_ATTACHMENT_BYTES","26214400"))

class Client:
    def __init__(self,s:Settings): self.s=s; self.base=f"https://{s.domain}/"
    async def get(self,session,path,params=None,bytes_=False):
        url=urljoin(self.base,path); headers={"Cookie":self.s.cookie,"Accept":"application/json, text/javascript, text/html, */*; q=0.01","X-Requested-With":"XMLHttpRequest"}
        async with session.get(url,params=params,headers=headers,allow_redirects=False) as response:
            if response.status in (301,302,303,307,308) and "login" in response.headers.get("Location","").lower(): raise SessionExpired("browser cookie expired; refresh APPFOLIO_COOKIE")
            if response.status in (401,403): raise SessionExpired("browser cookie rejected; refresh APPFOLIO_COOKIE")
            if response.status!=200: raise RuntimeError(f"GET {path} returned HTTP {response.status}")
            data=await response.read()
            if b"<form" in data[:10000].lower() and b"login" in data[:10000].lower(): raise SessionExpired("AppFolio returned a login page; refresh APPFOLIO_COOKIE")
            return data if bytes_ else data.decode(response.charset or "utf-8",errors="replace")

def write_raw(root:Path,run_id:str,name:str,data):
    path=root/run_id/name; path.parent.mkdir(parents=True,exist_ok=True); content=data if isinstance(data,bytes) else json.dumps(data,ensure_ascii=False,indent=2).encode(); path.write_bytes(content); return str(path.relative_to(root))

def set_org(conn,org): conn.execute("SELECT set_config('app.organization_id',%s,false)",(org,))

async def process_run(settings:Settings,run:dict):
    client=Client(settings); rid=str(run["id"]); stats={"parties_total":0,"parties_succeeded":0,"parties_failed":0,"pages_fetched":0,"records_received":0,"records_upserted":0,"records_failed":0}
    with psycopg.connect(settings.database_url,row_factory=dict_row) as conn:
        set_org(conn,settings.organization_id); parties=conn.execute("SELECT id,appfolio_type,appfolio_id,display_name,email,phone FROM people WHERE organization_id=%s AND appfolio_type IN ('tenant','owner') ORDER BY id",(settings.organization_id,)).fetchall();stats["parties_total"]=len(parties)
        conn.execute("UPDATE communication_runs SET status='running',started_at=now(),cookie_status='valid',parties_total=%s WHERE id=%s",(len(parties),rid));conn.commit()
    timeout=aiohttp.ClientTimeout(total=45)
    async with aiohttp.ClientSession(timeout=timeout) as session:
      for party in parties:
        try:
          # Stable party IDs are the only linkage. Detail HTML supplies private UI identifiers.
          detail=await client.get(session,f"/{party['appfolio_type']}s/{party['appfolio_id']}"); write_raw(settings.raw_dir,rid,f"parties/{party['appfolio_type']}-{party['appfolio_id']}.html",detail.encode())
          uid_match=re.search(r'(?:short_uid|shortUid)["\' :=]+([A-Za-z0-9_-]+)',detail); short_uid=uid_match.group(1) if uid_match else None
          records=[]
          if short_uid:
            page=1
            while True:
              text=await client.get(session,"/emails",{"short_uids[]":short_uid,"items_per_page":"100","omit_bodies":"false","page":str(page)});payload=json.loads(text);write_raw(settings.raw_dir,rid,f"emails/{party['appfolio_id']}-{page}.json",payload);parsed=parse_email_table(payload,page);stats["pages_fetched"]+=1
              for x in parsed["records"]:
                x["channel"]="email"
                if x.get("id"):
                  detail=await client.get(session,f"/emails/{x['id']}");write_raw(settings.raw_dir,rid,f"emails/details/{x['id']}.txt",detail.encode());x.update({k:v for k,v in parse_email_detail(detail).items() if v is not None})
                records.append(x)
              if page>=parsed["last_page"]:break
              page+=1
          if party.get("phone") and settings.sms_live:
            max_id=None;seen=set()
            while True:
              params={"phone_number":party["phone"],"limit":"50"};
              if max_id is not None:params["max_id"]=str(max_id)
              payload=json.loads(await client.get(session,"/sms",params));write_raw(settings.raw_dir,rid,f"sms/{party['appfolio_id']}-{max_id or 'latest'}.json",payload);batch=parse_sms(payload);stats["pages_fetched"]+=1;fresh=[x for x in batch if x["id"] not in seen]
              if not fresh:break
              for x in fresh:x["channel"]="sms";records.append(x);seen.add(x["id"])
              numeric=[int(x["id"]) for x in fresh if x["id"].isdigit()]
              if len(batch)<50 or not numeric:break
              new_max=min(numeric)-1
              if new_max==max_id:raise ContractError("repeated SMS cursor")
              max_id=new_max
          with psycopg.connect(settings.database_url,row_factory=dict_row) as conn:
            set_org(conn,settings.organization_id)
            for x in records:
              if not x.get("id"):stats["records_failed"]+=1;continue
              raw=json.dumps(x,sort_keys=True,default=str);checksum=hashlib.sha256(raw.encode()).hexdigest(); recipients=x.get("to");recipients=[recipients] if isinstance(recipients,str) else (recipients or [])
              occurred=x.get("sent_at") or None
              row=conn.execute("""INSERT INTO communications(organization_id,source,external_id,channel,party_id,run_id,direction,status,sender,recipients,subject,body,occurred_at,remote_href,thread_id,raw_reference,raw_checksum,last_synced_at) VALUES(%s,'experimental_browser',%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,now()) ON CONFLICT(organization_id,source,external_id) DO UPDATE SET party_id=excluded.party_id,run_id=excluded.run_id,direction=excluded.direction,status=excluded.status,sender=excluded.sender,recipients=excluded.recipients,subject=excluded.subject,body=excluded.body,occurred_at=excluded.occurred_at,remote_href=excluded.remote_href,thread_id=excluded.thread_id,raw_reference=excluded.raw_reference,raw_checksum=excluded.raw_checksum,last_seen_at=now(),last_synced_at=now() RETURNING id""",(settings.organization_id,x["id"],x["channel"],party["id"],rid,x.get("direction"),x.get("status"),x.get("from"),json.dumps(recipients),x.get("subject"),x.get("body"),occurred,x.get("href"),x.get("thread_id"),f"{rid}/{x['channel']}s",checksum)).fetchone();stats["records_upserted"]+=1
              for media in x.get("media",[]):
                if isinstance(media,str): media={"url":media,"filename":"attachment"}
                url=media.get("url") if isinstance(media,dict) else None
                if not url:continue
                content=await client.get(session,url,bytes_=True)
                if len(content)>settings.max_attachment_bytes: raise ContractError("attachment exceeds configured size limit")
                digest=hashlib.sha256(content).hexdigest();safe=re.sub(r"[^A-Za-z0-9._-]","_",media.get("filename") or f"{digest}.bin");rel=Path(rid)/x["channel"]/x["id"]/safe;target=settings.attachment_dir/rel;target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(content)
                conn.execute("INSERT INTO communication_attachments(organization_id,communication_id,external_id,filename,content_type,byte_size,remote_url,storage_path,checksum,download_status) VALUES(%s,%s,%s,%s,%s,%s,%s,%s,%s,'downloaded') ON CONFLICT(communication_id,remote_url) DO UPDATE SET byte_size=excluded.byte_size,storage_path=excluded.storage_path,checksum=excluded.checksum,download_status='downloaded'",(settings.organization_id,row["id"],media.get("id"),safe,media.get("content_type"),len(content),url,str(rel),digest))
            conn.commit();stats["records_received"]+=len(records);stats["parties_succeeded"]+=1
        except SessionExpired: raise
        except Exception as exc:
          stats["parties_failed"]+=1;log.warning("party=%s channel=communications failed: %s",party["appfolio_id"],type(exc).__name__)
          with psycopg.connect(settings.database_url) as conn:set_org(conn,settings.organization_id);conn.execute("INSERT INTO communication_run_errors(organization_id,run_id,party_id,code,safe_message) VALUES(%s,%s,%s,'party_failed',%s)",(settings.organization_id,rid,party["id"],str(exc)[:500]));conn.commit()
    status="partially_failed" if stats["parties_failed"] else "succeeded"
    with psycopg.connect(settings.database_url) as conn:set_org(conn,settings.organization_id);conn.execute("UPDATE communication_runs SET status=%s::sync_status,finished_at=now(),parties_succeeded=%s,parties_failed=%s,pages_fetched=%s,records_received=%s,records_upserted=%s,records_failed=%s WHERE id=%s",(status,stats["parties_succeeded"],stats["parties_failed"],stats["pages_fetched"],stats["records_received"],stats["records_upserted"],stats["records_failed"],rid));conn.commit()

async def main():
    s=Settings();s.raw_dir.mkdir(parents=True,exist_ok=True);s.attachment_dir.mkdir(parents=True,exist_ok=True)
    if not s.database_url:raise SystemExit("DATABASE_URL is required")
    while True:
      run=None
      with psycopg.connect(s.database_url,row_factory=dict_row) as conn:
        set_org(conn,s.organization_id);run=conn.execute("WITH candidate AS (SELECT id FROM communication_runs WHERE organization_id=%s AND status='pending' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1) UPDATE communication_runs r SET status='running',started_at=now() FROM candidate WHERE r.id=candidate.id RETURNING r.id",(s.organization_id,)).fetchone();conn.commit()
      if run:
        try:
          if not s.domain or not s.cookie:raise SessionExpired("APPFOLIO_DOMAIN and APPFOLIO_COOKIE are required")
          await process_run(s,run)
        except SessionExpired as exc:
          with psycopg.connect(s.database_url) as conn:set_org(conn,s.organization_id);conn.execute("UPDATE communication_runs SET status='failed',cookie_status='expired',error_summary=%s,finished_at=now() WHERE id=%s",(str(exc),run["id"]));conn.commit()
        except Exception as exc:
          log.exception("communication run failed without exposing request credentials")
          with psycopg.connect(s.database_url) as conn:set_org(conn,s.organization_id);conn.execute("UPDATE communication_runs SET status='failed',error_summary=%s,finished_at=now() WHERE id=%s",(str(exc)[:500],run["id"]));conn.commit()
      await asyncio.sleep(2)

if __name__=="__main__": asyncio.run(main())
