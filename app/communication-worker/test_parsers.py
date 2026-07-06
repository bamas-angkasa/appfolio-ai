import json, unittest
from pathlib import Path
from worker import parse_email_table, parse_sms, ContractError

class Parsers(unittest.TestCase):
    def test_email_table(self):
        payload={"thead_row":"<tr><th>Status</th><th>Subject</th></tr>","body_row_data":[{"data":[{"value":"Sent"},{"value":"Hello"}],"row_data_attributes":[{"key":"href","value":"/emails/42"}]}],"pagination":"Displaying: 1-1 of 1"}
        self.assertEqual(parse_email_table(payload,1)["records"][0]["id"],"42")
    def test_sms_shapes(self):
        self.assertEqual(parse_sms({"messages":[{"id":7,"body":"Hi"}]})[0]["id"],"7")
        with self.assertRaises(ContractError): parse_sms({"unexpected":[]})
    def test_sanitized_contract_fixtures(self):
        root=Path(__file__).parent/"fixtures"
        email=json.loads((root/"email_table.json").read_text())
        sms=json.loads((root/"sms_page.json").read_text())
        self.assertEqual(parse_email_table(email,1)["records"][0]["id"],"42")
        self.assertEqual(parse_sms(sms)[0]["thread_id"],"fixture-thread")

if __name__=="__main__": unittest.main()
