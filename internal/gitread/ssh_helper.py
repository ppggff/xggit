# Executed over an existing SSH account; never installed or written remotely.
import base64, errno, json, os, signal, stat, subprocess, sys, threading, struct
request = json.loads(base64.urlsafe_b64decode(sys.argv[1] + '=' * (-len(sys.argv[1]) % 4)))

def fail(message, code=74):
    sys.stderr.write('xggit-fs:' + str(message) + '\n')
    sys.exit(code)

def safe_parent(root, relative):
    if not os.path.isabs(root) or not relative or relative.startswith('/'):
        fail('invalid path')
    parts = relative.split('/')
    if any(p in ('', '.', '..') or '\x00' in p for p in parts):
        fail('invalid path')
    fd = os.open(os.path.realpath(root), os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        for part in parts[:-1]:
            new = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
            os.close(fd)
            fd = new
        return fd, parts[-1]
    except BaseException:
        os.close(fd)
        raise

op = request['op']
if op != 'git':
    signal.signal(signal.SIGALRM, lambda signum,frame:fail('timeout',124))
    signal.setitimer(signal.ITIMER_REAL,max(.05,request.get('timeout',20)))
if op == 'git':
    env = {k:v for k,v in os.environ.items() if not k.startswith('GIT_')}
    env.update(GIT_OPTIONAL_LOCKS='0', GIT_NO_LAZY_FETCH='1', GIT_TERMINAL_PROMPT='0',
               GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL='/dev/null', GIT_ATTR_NOSYSTEM='1', GIT_PAGER='cat', LC_ALL='C')
    child = None
    def terminate(signum, frame):
        if child is not None:
            try: os.killpg(child.pid, signal.SIGKILL)
            except ProcessLookupError: pass
        sys.exit(124)
    signal.signal(signal.SIGHUP, terminate)
    signal.signal(signal.SIGTERM, terminate)
    try:
        child = subprocess.Popen([request['git']] + request.get('args', []), env=env, stdin=subprocess.PIPE, start_new_session=True)
        # Git EOF and SSH channel EOF are distinct: framed data ends with a
        # zero length; the channel stays open until cancellation or completion.
        def input_frames():
            def exact(n):
                data = bytearray()
                while len(data) < n:
                    part = os.read(0,n-len(data))
                    if not part: raise EOFError()
                    data.extend(part)
                return data
            data = bytearray()
            try:
                while True:
                    size = struct.unpack('!I', exact(4))[0]
                    if size == 0: break
                    if size > 65536 or len(data)+size > 32*1024*1024:
                        raise ValueError('input frame limit')
                    data.extend(exact(size))
                def feed_git():
                    try:
                        child.stdin.write(data)
                        child.stdin.close()
                    except (BrokenPipeError, OSError): pass
                threading.Thread(target=feed_git,daemon=True).start()
                # Only cancellation closes this channel while Git is alive.
                os.read(0,1)
            except (EOFError, OSError, ValueError):
                pass
            if child.poll() is None:
                try: os.killpg(child.pid, signal.SIGKILL)
                except ProcessLookupError: pass
        threading.Thread(target=input_frames,daemon=True).start()
        status = child.wait(timeout=request.get('timeout',45))
        sys.exit(status if status >= 0 else 128-status)
    except subprocess.TimeoutExpired:
        terminate(None,None)
    except OSError as error:
        sys.stderr.write('xggit-helper:' + str(error) + '\n')
        sys.exit(127)
elif op in ('read','stat','submodule','metadata'):
    fd = None
    try:
        if op == 'metadata' and request['relative'] != 'shallow': fail('unsupported metadata')
        fd, name = safe_parent(request['root'], request['relative'])
        info = os.stat(name, dir_fd=fd, follow_symlinks=False)
        if op == 'submodule':
            if not stat.S_ISDIR(info.st_mode): fail('submodule is not a directory')
            childfd = os.open(name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
            try:
                os.stat('.git', dir_fd=childfd, follow_symlinks=False)
            finally: os.close(childfd)
            sys.stdout.write(json.dumps({'path':os.path.join(os.path.realpath(request['root']),request['relative'])}))
        elif stat.S_ISLNK(info.st_mode):
            if op == 'metadata': fail('metadata is not a regular file')
            data = os.fsencode(os.readlink(name, dir_fd=fd))
            if op == 'stat': sys.stdout.write(json.dumps({'size':len(data)}))
            elif len(data)>request['limit']: fail('content limit',73)
            else: sys.stdout.buffer.write(data)
        elif not stat.S_ISREG(info.st_mode): fail('not a regular file')
        elif op == 'stat': sys.stdout.write(json.dumps({'size':info.st_size}))
        else:
            filefd = os.open(name,os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK,dir_fd=fd)
            with os.fdopen(filefd,'rb') as stream:
                if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode): fail('not a regular file')
                data = stream.read(request['limit']+1)
                if len(data)>request['limit']: fail('content limit',73)
                sys.stdout.buffer.write(data)
    except FileNotFoundError as error: fail(error,72)
    except OSError as error: fail(error)
    finally:
        if fd is not None: os.close(fd)
else:
    fail('unknown operation')
