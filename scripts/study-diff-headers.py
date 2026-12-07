import argparse
import os,subprocess,tempfile,pathlib,re,time,statistics,json,bisect
parser=argparse.ArgumentParser(description='Read-only Git hunk emission study; creates its synthetic fixture in a temporary directory.')
parser.add_argument('--repo',required=True)
parser.add_argument('--old',required=True)
parser.add_argument('--new',required=True)
parser.add_argument('--path',required=True)
parser.add_argument('--output',required=True)
options=parser.parse_args()
out={'git':subprocess.check_output(['git','--version'],text=True).strip(),'units':'milliseconds','notes':'warm repeated CLI subprocess timings, not app end-to-end or SSH; prototype only default Section lookup and range formatting'}
env=dict(os.environ,GIT_CONFIG_GLOBAL=os.devnull,GIT_CONFIG_NOSYSTEM='1',LC_ALL='C')
def timed(args):
 t=time.perf_counter_ns();p=subprocess.run(args,env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE);d=(time.perf_counter_ns()-t)/1e6
 if p.returncode not in (0,1):raise RuntimeError(p.stderr.decode())
 return p.stdout,d
with tempfile.TemporaryDirectory(prefix='xggit-hunk-study-') as tmp:
 root=pathlib.Path(tmp);old=[]
 for i in range(50000):old.append((f'int function_{i//50}(void)' if i%50==0 else f'    statement_{i};').encode()+b'\n')
 new=list(old)
 for i in (25,25025,49975):new[i]=b'    changed_statement();\n'
 (root/'old.c').write_bytes(b''.join(old));(root/'new.c').write_bytes(b''.join(new))
 candidates=[(i,l[:80].rstrip()) for i,l in enumerate(old) if l[:1] and (65<=l[0]<=90 or 97<=l[0]<=122 or l[0] in (95,36))]
 starts=[i for i,_ in candidates]
 pattern=rb'^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(?: (.*))?$'
 samples=[];queries=[];mismatches=[]
 for u in (0,3,20,50,100,2147483647):
  args=['git','diff','--no-index','--no-ext-diff','--no-textconv','--no-color',f'-U{u}',str(root/'old.c'),str(root/'new.c')]
  payload,_=timed(args)
  times=[timed(args)[1] for _ in range(10)]
  headers=[]
  for l in payload.splitlines():
   m=re.match(pattern,l)
   if not m:continue
   os_,oc,ns,nc,section=m.groups();oc=int(oc) if oc else 1;nc=int(nc) if nc else 1
   start=int(os_)-1 if oc else int(os_)
   k=bisect.bisect_left(starts,start)-1;got=candidates[k][1] if k>=0 else b''
   if got!=(section or b''):mismatches.append({'context':u,'actual':l.decode(),'prototype':got.decode()})
   headers.append(l.decode());queries.append((int(os_),oc,int(ns),nc,start))
  samples.append({'context':u,'median_ms':round(statistics.median(times),3),'max_ms':round(max(times),3),'output_bytes':len(payload),'headers':headers})
 out['fixture']={'lines':50000,'bytes':sum(map(len,old)),'git_samples':samples,'default_section_mismatches':mismatches}
 def lookup(q):
  os_,oc,ns,nc,start=q;k=bisect.bisect_left(starts,start)-1;section=candidates[k][1] if k>=0 else b''
  return f'@@ -{os_}{","+str(oc) if oc!=1 else ""} +{ns}{","+str(nc) if nc!=1 else ""} @@'.encode()+(b' '+section if section else b'')
 measurements=[]
 for _ in range(10):
  t=time.perf_counter_ns()
  for i in range(10000):lookup(queries[i%len(queries)])
  measurements.append((time.perf_counter_ns()-t)/1e6/10000)
 out['prototype_header_median_ms']=round(statistics.median(measurements),6)
path=['git','-C',options.repo,'diff','--no-ext-diff','--no-textconv','--no-color',options.old,options.new]
out['repository_sample']={}
for u in (3,20,100,2147483647):
 args=path+[f'-U{u}','--',options.path];payload,_=timed(args);ts=[timed(args)[1] for _ in range(10)]
 out['repository_sample'][str(u)]={'median_ms':round(statistics.median(ts),3),'max_ms':round(max(ts),3),'output_bytes':len(payload)}
pathlib.Path(options.output).write_text(json.dumps(out,ensure_ascii=False,indent=2))
print(json.dumps(out,ensure_ascii=False,indent=2))
