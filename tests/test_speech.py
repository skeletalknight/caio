"""Speech recognition with whisper.cpp, which is a stand-in here: what the setup installs and writes, and what stays."""

import base64
import http.server
import json
import os
import re
import sys
import threading

from phone import Phone, also_sealed
from world import B, share, stub, until

# The stand-in tells in a file what it was asked. ffmpeg is one as well, so that a Linux machine without it passes.
WHISPER = '''[ "$1" = --help ] && { echo "--vad-model"; exit; }
printf '%s\\n' "$@" > $HOME/asked; ls "$TMPDIR" > $HOME/beside
while [ $# -gt 0 ]; do [ "$1" = -f ] && sound=$2; shift; done
[ "$(head -c 4 $sound)" = RIFF ] || { echo "no sound" >&2; exit 1; }
case $(cat $sound) in *sample*) echo " ask what you can do for your country.";; *) echo " 看一下报错";; esac'''
FFMPEG = '''while [ $# -gt 1 ]; do [ "$1" = -i ] && from=$2; shift; done
case $(head -c 40 "$from" | tr -d '\\0') in *ftyp*) kind=sample;; *) kind=other;; esac; printf "RIFF $kind" > "$1"'''


class Mirror:
    """A server that breaks off every answer after a part of it, and can be asked what it was sent."""

    def __init__(self, files):
        asked = self.asked = []

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                at = int((re.match(r'bytes=(\d+)-', self.headers.get('Range', '')) or [0, 0])[1])
                name = os.path.basename(self.path)
                asked.append((name, at))
                if name not in files:
                    return self.send_error(404)
                self.send_response(206 if at else 200)
                self.send_header('Content-Length', str(len(files[name]) - at))
                self.end_headers()
                self.wfile.write(files[name][at:at + 400000])
                self.close_connection = True

            def log_message(self, *_):
                pass

        self.server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Handler)
        self.url = f'http://127.0.0.1:{self.server.server_port}'
        threading.Thread(target=self.server.serve_forever, daemon=True).start()


def speech(w, *args, far=False, **env):
    w.env.update(NO_PROXY='127.0.0.1', **env)
    return w.caio('speech', *args, far=far)


def setting(w):
    return json.load(open(f'{w.home}/.config/caio/config.json')).get('speech')


def test_speech_download(w):
    """A download goes on where the connection broke, and a file that is not the expected one is not used."""
    stub(f'{w.home}/bin/whisper-cli', WHISPER)
    stub(f'{w.home}/bin/ffmpeg', FFMPEG)
    wrong = {'ggml-silero-v6.2.0.bin': b'x' * 885098}
    m = Mirror(wrong)
    r = speech(w, '--model', 'small', HF_ENDPOINT=m.url)
    assert '加上 --yes' in r.stderr and '190 MB' in r.stdout and not m.asked, r
    r = speech(w, '--model', 'small', '--yes')
    assert m.asked == [('ggml-silero-v6.2.0.bin', at) for at in (0, 400000, 800000)], m.asked
    assert r.returncode and '不是预期的内容' in r.stderr, r
    assert os.listdir(f'{w.home}/.cache/caio/speech') == [], 'the wrong file is kept'
    assert setting(w) is None
    wrong.clear()
    r = speech(w, '--model', 'small', '--yes')
    assert r.returncode and '404' in r.stderr and 'HF_ENDPOINT' in r.stderr and '/.cache/caio/speech' in r.stderr, r


def test_speech_of_the_user(w):
    """The command somebody has chosen is replaced only after a question, and never removed."""
    w.settings(speech='~/bin/mine --lang zh')
    r = speech(w, '--off')
    assert r.returncode and 'config.json' in r.stderr and setting(w) == '~/bin/mine --lang zh', r
    stub(f'{w.home}/bin/whisper-cli', WHISPER)
    stub(f'{w.home}/bin/ffmpeg', FFMPEG)
    for model in ((), ('--model', f'{w.home}/bin/ffmpeg')):
        r = speech(w, *model)
        assert r.returncode and '加上 --yes' in r.stderr and '~/bin/mine --lang zh' in r.stdout and setting(w) == '~/bin/mine --lang zh', r


def test_speech_of_a_file(w):
    """A recording is read with the model that was set up, be it one of the user with a strange name."""
    stub(f'{w.home}/bin/whisper-cli', WHISPER)
    stub(f'{w.home}/bin/ffmpeg', FFMPEG)
    os.makedirs(f'{w.home}/.cache/caio/speech')
    own = f"{w.home}/it's mine.bin"
    for path in (own, f'{w.home}/.cache/caio/speech/ggml-silero-v6.2.0.bin', f'{w.home}/sound'):
        open(path, 'w').close()
    r = speech(w, f'{w.home}/sound')
    assert 'caio speech' in r.stderr and '不见了' in r.stderr, r
    w.settings(speech="caio speech --model '" + own.replace("'", "'\\''") + "'")
    os.makedirs(f'{w.home}/tmp')
    r = speech(w, f'{w.home}/sound', TMPDIR=f'{w.home}/tmp')
    assert r.stdout == '看一下报错\n' and own in open(f'{w.home}/asked').read(), r
    assert speech(w, f'{w.home}/nothing').returncode
    assert os.listdir(f'{w.home}/tmp') == [], 'files are left'


def test_speech_old_whisper(w):
    """A version that makes up words in silence does not count."""
    stub(f'{w.home}/bin/whisper-cli', 'echo "usage: whisper-cli [options]"')
    stub(f'{w.home}/bin/ffmpeg', FFMPEG)
    stub(f'{w.home}/bin/brew', f'echo "$@" > {w.home}/brewed; echo "no network" >&2; exit 1')
    r = speech(w, '--model', 'small')
    if sys.platform == 'darwin' and not any(os.path.exists(f'{d}/whisper-cli') for d in ('/opt/homebrew/bin', '/usr/local/bin')):
        assert 'brew install whisper-cpp' in r.stdout and not os.path.exists(f'{w.home}/brewed'), r
        r = speech(w, '--model', 'small', '--yes')
        assert open(f'{w.home}/brewed').read() == 'install whisper-cpp\n' and r.returncode, r
        assert setting(w) is None
    elif sys.platform == 'linux':
        assert '官方的 Linux 版本' in r.stdout, r


@also_sealed
def test_relay_phone_speech(w):
    """What is said to a phone is recognised by caio's own command, also if caio is in no PATH there. The program is told the
    language of the phone, and nothing stays."""
    stub(f'{w.home}/bin/whisper-cli', WHISPER)
    stub(f'{w.home}/bin/ffmpeg', FFMPEG)
    mac = w.at('mac')
    w.history(B, '看图', far='mac')
    share(w)
    p = Phone(w).pair()
    able = lambda: any(m['label'] == 'mac' and m.get('speech') for m in p.sessions()['machines'])
    p.session('看图')
    assert not able()
    w.settings('mac', speech='caio speech --model small')
    until(able, 'the phone does not learn of it', 25)
    said = {'m': 'mac', 'audio': base64.b64encode(b'sound').decode(), 'hint': '看图', 'lang': 'zh-CN'}
    missing = p.api('/api/speech', said, 409)
    assert 'ggml-small-q5_1.bin' in missing['error'], missing
    os.makedirs(f'{mac}/.cache/caio/speech')
    for name in ('ggml-small-q5_1.bin', 'ggml-silero-v6.2.0.bin'):
        open(f'{mac}/.cache/caio/speech/{name}', 'w').close()
    heard = p.api('/api/speech', said)
    assert heard == {'text': '看一下报错'}, heard
    asked = open(f'{mac}/asked').read()
    assert '分支、提交' in asked and '看图' in asked and '-l\nauto\n' in asked and '--vad\n' in asked, asked
    assert 'caio-speech-' in open(f'{mac}/beside').read(), 'it leaves its files elsewhere'
    assert not [d for d in os.listdir(f'{mac}/.local/state/caio') if d.startswith('speech-')], 'what was said is kept'
    assert p.api('/api/speech', {**said, 'lang': 'en-US'}) and 'branch, commit' in open(f'{mac}/asked').read()
    assert re.search('✓ 语音识别 .*small', w.caio('doctor', far='mac').stdout), w.caio('doctor', far='mac').stdout
