"""The command in the README that installs caio, with releases on this computer."""

import hashlib
import http.server
import io
import os
import platform
import subprocess
import tarfile
import threading

from world import CAIO, HERE

ROOT = os.path.dirname(HERE)


def test_install(w):
    """It installs the latest release or a certain one, only if it is complete, and does not touch what is there otherwise."""
    system, arch = platform.system().lower(), {'x86_64': 'amd64', 'amd64': 'amd64', 'aarch64': 'arm64', 'arm64': 'arm64'}[platform.machine().lower()]

    def release(version):
        raw = io.BytesIO()
        with tarfile.open(fileobj=raw, mode='w:gz', compresslevel=1) as t:
            t.add(CAIO, f'caio-{version}/caio-{system}-{arch}')
            t.add(f'{ROOT}/scripts/install.sh', f'caio-{version}/install.sh')
        name = f'caio-{version}.tar.gz'
        return {name: raw.getvalue(), 'SHA256SUMS': f'{hashlib.sha256(raw.getvalue()).hexdigest()}  {name}\n'.encode()}
    good = release('0.1.0')
    files = {f'/download/v0.1.0/{n}': v for n, v in good.items()}

    class Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path.startswith('/latest/download/'):  # as GitHub does
                self.send_response(302)
                self.send_header('Location', self.path.replace('/latest/download/', '/download/v0.1.0/'))
                return self.end_headers()
            body = files.get(self.path)
            self.send_response(200 if body else 404)
            self.send_header('Content-Length', str(len(body or b'')))
            self.end_headers()
            self.wfile.write(body or b'')

        def log_message(self, *_):
            pass
    server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    script = open(f'{ROOT}/install.sh').read()

    def install(*args, text=script, **env):
        os.makedirs(w.home + '/tmp', exist_ok=True)
        return subprocess.run(['sh', '-s', *args], input=text, capture_output=True, text=True, env={**w.env, 'TMPDIR': w.home + '/tmp', 'CAIO_RELEASES': f'http://127.0.0.1:{server.server_port}', **env})
    program = f'{w.home}/.local/bin/caio'
    try:
        for cut in (400, 900, len(script) - 12):  # the connection breaks while the script itself is loaded
            install(text=script[:cut])
            assert not os.path.exists(program), cut
        damaged = {**good, 'caio-0.1.0.tar.gz': good['caio-0.1.0.tar.gz'][:-100]}
        for what, wrong in {'damaged': damaged, 'not the expected one': {**good, 'SHA256SUMS': b'0  ../../x.tar.gz\n'}, 'no such release': {}}.items():
            files.clear(), files.update({f'/download/v0.1.0/{n}': v for n, v in wrong.items()})
            r = install()
            assert r.returncode and what in r.stderr and not os.path.exists(f'{w.home}/.local/lib/caio'), (what, r)
        files.update({f'/download/v0.1.0/{n}': v for n, v in good.items()})
        for args in ((), ('v0.1.0',)):  # the second time it updates
            r = install(*args)
            assert r.returncode == 0 and 'Installed ' + program in r.stdout, r
        here = subprocess.run([program, 'version'], capture_output=True, text=True, env=w.env).stdout
        assert here == w.caio('version').stdout, here
        assert install(PREFIX=f'{w.home}/other').returncode == 0 and os.path.exists(f'{w.home}/other/bin/caio')
        for wrong in ('0.1.0', 'v9.9.9', '--help'):
            assert install(wrong).returncode, wrong
        assert subprocess.run(['ls', '-A', w.home + '/tmp'], capture_output=True, text=True).stdout == ''
    finally:
        server.shutdown()
