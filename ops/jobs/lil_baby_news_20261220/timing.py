import json
import os
import sys
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
BASE = 'http://127.0.0.1:8000'
auth = open(os.path.join(HERE, '.tok')).read().strip()
headers = {'X-Velox-Admin-Token': auth}
jobs = json.load(open(os.path.join(HERE, 'jobs.json')))
vid = sys.argv[1] if len(sys.argv) > 1 else 'lil_baby-6LvK5TYFc84'
d = json.loads(urllib.request.urlopen(
    urllib.request.Request(f'{BASE}/api/jobs/{jobs[vid]}', headers=headers), timeout=30).read())
print('status:', d.get('status'))
evs = d.get('events', [])
t0 = None
for e in evs:
    ts = e.get('ts') or e.get('timestamp') or e.get('time') or ''
    typ = e.get('type') or ''
    msg = str(e.get('data', {}).get('message', ''))[:100]
    print(str(ts)[-9:], typ, msg)
