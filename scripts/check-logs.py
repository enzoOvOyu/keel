#!/usr/bin/env python3
"""Prove API -> Collector -> Loki delivery, not just container liveness."""
import json
import time
import uuid
from urllib.request import Request, urlopen
from urllib.parse import urlencode
request_id='phase0-'+uuid.uuid4().hex
with urlopen(Request('http://127.0.0.1:8082/api/v1/health',headers={'X-Request-ID':request_id}),timeout=5) as r:
    assert json.load(r)['request_id']==request_id
for _ in range(30):
    query=urlencode({'query':'{service_name="keel-api"} | request_id = "'+request_id+'"','since':'5m','limit':20})
    with urlopen('http://127.0.0.1:3100/loki/api/v1/query_range?'+query,timeout=5) as r:
        data=json.load(r)
    if data['data']['result']:
        print('PASS: request_id correlated through API -> OpenTelemetry Collector -> Loki')
        break
    time.sleep(1)
else:
    raise SystemExit('FAIL: log delivery not observed in Loki')
