"""Run with one or more experiment directories. No binary execution."""
import sys,csv,statistics as st,collections as co,math
from pathlib import Path
def summary(d):
    def read(name):
        return list(csv.DictReader((d/name).open(encoding='utf-8-sig')))
    e,m=read('events.csv'),read('metrics.csv')
    t=list(csv.reader((d/'trace.csv').open()))
    c=co.Counter(row[3] for row in t)
    logins=len((d/'mock.csv').read_text().splitlines())
    print(d.name,e[-1]['event'],e[-1]['value'],dict(c),'logins',logins)
    for scenario in dict.fromkeys(x['case'] for x in e if x['event']=='begin'):
        v=sorted(int(x['value']) for x in e if x['case']==scenario and x['event']=='pass')
        n=sum(x['case']==scenario and x['event']=='begin' for x in e)
        print(scenario,len(v),n,st.median(v) if v else '-',v[math.ceil(len(v)*.95)-1] if v else '-',max(v,default='-'))
    def delta(k):return int(m[-1][k])-int(m[0][k])
    print('samples',len(m),'CPU%',round(100*delta('cpu_ms')/delta('elapsed_ms'),3) if len(m)>1 else '-')
    for k in ['private','working','handles','threads']:
        v=[int(x[k]) for x in m]
        print(k,st.median(v),max(v))
    print('unexpected starts',c['start']-sum(int(r[4]) for r in t if r[3]=='expected')-1-sum(r['case']=='steady' and r['event']=='steady_begin' for r in e))
for path in sys.argv[1:]:summary(Path(path))
