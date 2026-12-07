#!/usr/bin/env python3
"""Create isolated recovery samples. Never accepts or modifies an existing repo."""
import hashlib,json,os,pathlib,subprocess,sys,tempfile
root=pathlib.Path(tempfile.mkdtemp(prefix='xggit-recovery-'))
env={k:v for k,v in os.environ.items() if not k.startswith('GIT_')}
env.update(GIT_CONFIG_GLOBAL='/dev/null',GIT_CONFIG_NOSYSTEM='1',GIT_AUTHOR_NAME='Recovery Fixture',GIT_AUTHOR_EMAIL='recovery@example.test',GIT_COMMITTER_NAME='Recovery Fixture',GIT_COMMITTER_EMAIL='recovery@example.test')
def git(repo,*args,fail=False):
 p=subprocess.run(['/usr/bin/git','-C',str(repo),'-c','commit.gpgsign=false',*args],env=env,capture_output=True,text=True)
 if (p.returncode!=0)!=fail:raise RuntimeError(str(args)+' '+p.stdout+p.stderr)
 return p.stdout.strip()
def init(name):
 repo=root/name;repo.mkdir();git(repo,'init','-b','main');return repo
def put(repo,name,text):
 p=repo/name;p.parent.mkdir(exist_ok=True,parents=True);p.write_text(text)
def commit(repo,msg):
 git(repo,'add','.');git(repo,'commit','-m',msg);return git(repo,'rev-parse','HEAD')
conflict=init('conflict');put(conflict,'regular.txt','base\n');put(conflict,'deleted.txt','base\n');commit(conflict,'BASE')
git(conflict,'checkout','-b','theirs');put(conflict,'regular.txt','theirs\n');put(conflict,'deleted.txt','theirs\n');put(conflict,'added.txt','theirs\n');commit(conflict,'THEIRS')
git(conflict,'checkout','main');put(conflict,'regular.txt','ours\n');git(conflict,'rm','deleted.txt');put(conflict,'added.txt','ours\n');commit(conflict,'OURS');git(conflict,'merge','theirs',fail=True)
navigation=init('navigation');put(navigation,'README.md','old version\n');put(navigation,'src/a/file.txt','old nested\n');put(navigation,'src/b/file.txt','other\n');old=commit(navigation,'OLD directory fixture');put(navigation,'README.md','new version\n');put(navigation,'src/a/file.txt','new nested\n');new=commit(navigation,'NEW directory fixture')
shallow=root/'shallow'
subprocess.run(['/usr/bin/git','clone','--depth=1','--no-local','file://'+str(navigation),str(shallow)],env=env,check=True,capture_output=True)
promisor=init('promisor');put(promisor,'README.md','recovered payload\n');head=commit(promisor,'PROMISOR missing blob');blob=git(promisor,'rev-parse','HEAD:README.md');git(promisor,'config','core.repositoryformatversion','1');git(promisor,'config','extensions.partialClone','origin');git(promisor,'config','remote.origin.promisor','true');git(promisor,'config','remote.origin.url','xggitprobe::unused');git(promisor,'config','protocol.xggitprobe.allow','always')
object_path=promisor/'.git/objects'/blob[:2]/blob[2:];held=root/'held-blob';object_path.rename(held)
bin=root/'bin';bin.mkdir()
(bin/'git-remote-xggitprobe').write_text('#!/bin/sh\nprintf called >> "'+str(root/'remote-called')+'"\nexit 1\n');(bin/'git-remote-xggitprobe').chmod(0o755)
wrapper=bin/'git';wrapper.write_text('#!'+sys.executable+'\n'+'''import json,os,pathlib,sys,time
root=pathlib.Path(__file__).parent.parent
args=sys.argv[1:]
if 'ls-tree' in args:
 with (root/'reads.jsonl').open('a') as f:f.write(json.dumps({'pid':os.getpid(),'args':args})+'\\n')
 if '-l' in args and args[-1].endswith(':src/a'):
  while (root/'gate').exists():time.sleep(.05)
os.execv('/usr/bin/git',['git',*args])
''');wrapper.chmod(0o755)
repos=dict(conflict=str(conflict),navigation=str(navigation),shallow=str(shallow),promisor=str(promisor))
baseline={name:{part:hashlib.sha256((pathlib.Path(repo)/'.git'/part).read_bytes()).hexdigest() for part in ['HEAD','index','config']} for name,repo in repos.items()}
manifest=dict(root=str(root),repos=repos,bin=str(bin),old=old,new=new,promisor_head=head,missing_blob=blob,object_path=str(object_path),held_blob=str(held),baseline=baseline)
(root/'manifest.json').write_text(json.dumps(manifest,indent=2));print(json.dumps(manifest))
