import json
import os
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
BASE = 'http://127.0.0.1:8000'
auth = open(os.path.join(HERE, '.tok')).read().strip()
headers = {'X-Velox-Admin-Token': auth}
with open(os.path.join(HERE, 'jobs.json')) as fh:
    jobs = json.load(fh)
try:
    with open(os.path.join(HERE, 'jobs-history.json')) as fh:
        hist = json.load(fh)
except FileNotFoundError:
    hist = {}
VIDS = ['lil_baby-l3WchiZFZtQ', 'lil_baby-nUiaKH7lIrs', 'lil_baby-pIArdmqwqU8',
        'lil_baby-rvZQrdZ43OE', 'lil_baby-xqZd850DDcg']
for vid in VIDS:
    if vid not in hist:
        hist[vid] = jobs.get(vid)
    with open(os.path.join(HERE, 'payloads', vid + '.json'), 'rb') as fh:
        data = fh.read()
    req = urllib.request.Request(
        BASE + '/api/clips/process', data=data, method='POST',
        headers={'X-Velox-Admin-Token': auth, 'Content-Type': 'application/json',
                 'Idempotency-Key': 'clips-lilbaby-20261220-r2-' + vid})
    body = json.loads(urllib.request.urlopen(req, timeout=120).read().decode())
    print('RESUBMIT r2', vid, 'job_id=', body.get('job_id'))
    jobs[vid] = body.get('job_id')
with open(os.path.join(HERE, 'jobs.json'), 'w') as fh:
    json.dump(jobs, fh, indent=1)
with open(os.path.join(HERE, 'jobs-history.json'), 'w') as fh:
    json.dump(hist, fh, indent=1)
print('jobs.json aggiornato')
