#!/usr/bin/env python3
import json,subprocess,shlex,argparse
from pathlib import Path
parser=argparse.ArgumentParser(description='Read-only remote Git execution timing for an SSH Diff measurement report')
parser.add_argument('input',type=Path)
parser.add_argument('--output',required=True,type=Path)
args=parser.parse_args()
report=json.loads(args.input.read_text())
script=r'''
import os,json,subprocess,time,hashlib
repo=__REPO__
new=__COMMIT__
files=__FILES__
env={k:v for k,v in os.environ.items() if not k.startswith('GIT_')}
env.update(GIT_OPTIONAL_LOCKS='0',GIT_NO_LAZY_FETCH='1',GIT_TERMINAL_PROMPT='0',GIT_CONFIG_NOSYSTEM='1',GIT_CONFIG_GLOBAL='/dev/null',GIT_ATTR_NOSYSTEM='1',GIT_PAGER='cat',LC_ALL='C')
base=['git','--no-pager','--no-optional-locks','--no-lazy-fetch','--literal-pathspecs','-c','core.fsmonitor=false','-c','core.untrackedCache=false','-c','diff.external=','-c','core.quotePath=false','-c','color.ui=false','-C',repo]
def run(args):return subprocess.run(base+args,env=env,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
old=run(['rev-parse',new+'^']).stdout.decode().strip()
common=run(['rev-parse','--path-format=absolute','--git-common-dir']).stdout.decode().strip()
def metadata():
 out={}
 for name in ['HEAD','config','index']:
  try:
   with open(os.path.join(common,name),'rb') as f:out[name]=hashlib.sha256(f.read()).hexdigest()
  except FileNotFoundError:pass
 return out
before=metadata();samples=[]
for repeat in range(5):
 for path in files:
  spec=new+':'+path;oldspec=old+':'+path
  diff=['diff','--no-ext-diff','--no-textconv','--no-color','--find-renames','--ignore-submodules=none',old,new,'--patch']
  commands=[['ls-tree','-z',new,'--',path],['cat-file','-s',spec],['cat-file','-s',spec],['cat-file','-s',oldspec],diff+['--unified=2147483647','--',path],diff+['--unified=3','--',path],['cat-file','-s',spec],['cat-file','blob',spec],['check-attr','-z','diff','--',path],['config','--null','--get-regexp','^diff\\.']]
  calls=[];start=time.monotonic_ns()
  for args in commands:
   at=time.monotonic_ns();r=run(args);calls.append({'operation':args[0],'ms':(time.monotonic_ns()-at)/1e6,'exit':r.returncode,'bytes':len(r.stdout)})
  samples.append({'round':repeat+1,'path':path,'ms':(time.monotonic_ns()-start)/1e6,'calls':calls})
print(json.dumps({'gitVersion':run(['--version']).stdout.decode().strip(),'old':old,'new':new,'metadataUnchanged':before==metadata(),'samples':samples},indent=2))
'''
script=script.replace('__REPO__',repr(report['Repository'])).replace('__COMMIT__',repr(report['Commit'])).replace('__FILES__',repr(list(dict.fromkeys(x['path'] for x in report['Samples']))))
cmd=['ssh','-T','-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','UpdateHostKeys=no','-o','ControlMaster=no','-o','ControlPath=none','-o','ConnectTimeout=8','-o','ForwardAgent=no','-o','ClearAllForwardings=yes','-o','PermitLocalCommand=no','-o','RemoteCommand=none','--',report['Host'],shlex.join(['python3','-I','-S','-B','-c',script])]
r=subprocess.run(cmd,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=60)
if r.returncode:raise SystemExit(r.stderr.decode())
args.output.write_bytes(r.stdout)
out=json.loads(r.stdout);print('remoteGit',out['gitVersion'],'metadataUnchanged',out['metadataUnchanged'],'samples',len(out['samples']))
