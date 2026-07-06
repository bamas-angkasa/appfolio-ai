import Link from "next/link";
import { api } from "../../../lib/api";
export const dynamic="force-dynamic";
const kinds=["properties","units","tenants","occupancies","owners","vendors"];
function value(v:unknown){if(v===null||v===undefined||v==="")return "Not provided";if(typeof v==="string"&&v.includes("T")&&!Number.isNaN(Date.parse(v)))return new Date(v).toLocaleString();return String(v)}
export default async function Page({params,searchParams}:{params:Promise<{kind:string}>;searchParams:Promise<{page?:string}>}){
 const {kind}=await params;if(!kinds.includes(kind))return <div className="empty">Unknown canonical dataset.</div>;
 const incoming=await searchParams;const page=Math.max(1,Number(incoming.page)||1);const result=await api.directory(kind,page);
 return <><div className="title"><div><p className="eyebrow">Official Reports API · canonical projection</p><h1>{kind[0].toUpperCase()+kind.slice(1)}</h1><p>{result.total} normalized records. Page {result.page}.</p></div></div>
 <nav className="tabs">{kinds.map(x=><Link className={x===kind?"active":""} href={`/data/${x}`} key={x}>{x}</Link>)}</nav>
 <div className="table">{result.items.length===0?<div className="empty">No normalized {kind} have been synced.</div>:result.items.map((item,i)=><div className="record" key={String(item.id??i)}>{Object.entries(item).filter(([k])=>k!=="id").map(([k,v])=><div key={k}><small>{k.replaceAll("_"," ")}</small><span>{value(v)}</span></div>)}</div>)}</div>
 <div className="pager">{page>1&&<Link href={`/data/${kind}?page=${page-1}`}>← Previous</Link>}{result.next_page&&<Link href={`/data/${kind}?page=${result.next_page}`}>Next →</Link>}</div></>
}
