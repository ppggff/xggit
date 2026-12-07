#!/usr/bin/env python3
"""Create an explicitly requested disposable remote repository for native file tests."""
import argparse
import json
from pathlib import Path
import shlex
import subprocess

REMOTE = r'''
import base64,json,os,pathlib,subprocess,tempfile
root=pathlib.Path(tempfile.mkdtemp(prefix='xggit-native-files-qa-',dir='/tmp'))
repo=root/'repo';repo.mkdir()
env={k:v for k,v in os.environ.items() if not k.startswith('GIT_')}
env.update(GIT_CONFIG_GLOBAL='/dev/null',GIT_CONFIG_NOSYSTEM='1',GIT_AUTHOR_NAME='Native Files QA',GIT_AUTHOR_EMAIL='native@example.test',GIT_COMMITTER_NAME='Native Files QA',GIT_COMMITTER_EMAIL='native@example.test')
def git(*args):
 return subprocess.check_output(['git','-C',str(repo),'-c','commit.gpgsign=false','-c','core.hooksPath=/dev/null',*args],env=env,stderr=subprocess.DEVNULL,text=True).strip()
git('init','-q')
(repo/'README.md').write_text('# Native files QA\n\noriginal\n')
git('add','.');git('commit','-qm','baseline')
(repo/'README.md').write_text('# Native files QA\n\nchanged\n')
(repo/'dir').mkdir()
(repo/"dir/中文 '\n $ [x].bin").write_bytes(b'before\x00\xff\nafter')
(repo/'link').symlink_to('missing\n\n')
(root/'outside').mkdir();(root/'outside/secret').write_text('owned outside data')
(repo/'outside-link').symlink_to(root/'outside',target_is_directory=True)
(repo/'image.png').write_bytes(base64.b64decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+ip1sAAAAASUVORK5CYII='))
(repo/'denied.txt').write_text('permission fixture')
child=repo/'child';child.mkdir()
subprocess.run(['git','init','-q',str(child)],env=env,check=True)
subprocess.run(['git','-C',str(child),'-c','commit.gpgsign=false','-c','core.hooksPath=/dev/null','commit','--allow-empty','-qm','child'],env=env,check=True)
(repo/'.gitmodules').write_text('[submodule "child"]\n path = child\n url = /unused/native-fixture\n')
git('add','.');git('commit','-qm','native file fixtures')
head=git('rev-parse','HEAD');(repo/'.git/shallow').write_text(head+'\n')
(repo/'preview.png').write_bytes((repo/'image.png').read_bytes())
(repo/'README.md').write_text('# Native files QA\n\nworking change\n')
(repo/'denied.txt').chmod(0)
with (repo/'large.bin').open('wb') as f:f.truncate(16*1024*1024)
os.mkfifo(repo/'fifo')
print(json.dumps({'root':str(root),'repo':str(repo),'head':head,'binary':"dir/中文 '\n $ [x].bin"}))
'''

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--host',required=True)
    parser.add_argument('--output',required=True,type=Path)
    args=parser.parse_args()
    if args.output.exists():
        parser.error('output receipt already exists')
    result=subprocess.run(['ssh','-T','-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','UpdateHostKeys=no','-o','ConnectTimeout=8','--',args.host,'python3 -I -c '+shlex.quote(REMOTE)],capture_output=True,text=True,check=True)
    receipt=json.loads(result.stdout)
    receipt['host']=args.host
    args.output.write_text(json.dumps(receipt,ensure_ascii=False,indent=2))
    args.output.chmod(0o600)
    print(json.dumps(receipt,ensure_ascii=False))

if __name__=='__main__':
    main()
