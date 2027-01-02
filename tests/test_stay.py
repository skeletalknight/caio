"""What keeps a computer within reach: caio starts with it, and it does not fall asleep while it has power."""

import json
import os
import plistlib
import shlex
import subprocess
import sys
import time

from phone import can_seal
from world import B, CAIO, Terminal, free_port, share, stub, until

MAC = sys.platform == 'darwin'


def cron(w, far):
    """A table of cron for one machine. The real one is not for tests."""
    home = w.at(far)
    stub(f'{w.home}/bin/crontab', '''case "$1" in
-l) [ -e "$HOME/cron" ] && exec cat "$HOME/cron"; echo "no crontab for you" >&2; exit 1;;
-r) rm "$HOME/cron";;
-) cat > "$HOME/cron.new"
  if awk 'length > 1000 { exit 1 }' "$HOME/cron.new"; then mv "$HOME/cron.new" "$HOME/cron"; else echo '"-":1: command too long' >&2; exit 1; fi;;
esac''')
    return f'{home}/cron'


def test_relay_stay_start(w):
    """After the computer has started, the connection comes back without a window, also where nothing but the directories of
    the system is known. What the user has there stays as it is."""
    w.env['PATH'] += ''.join(f':/mnt/c/Program Files/Program {i} 100%/bin' for i in range(40))  # as in WSL. Cron takes 1000 characters
    w.history(B, '启动以后', far='mac')
    table = cron(w, 'mac')
    with open(table, 'w') as f:
        f.write('# mine\n5 4 * * * backup 100%\n')
    agent = f'{w.at("mac")}/Library/LaunchAgents/io.github.skeletalknight.caio.plist' if MAC else f'{w.at("mac")}/.local/state/caio/start.sh'
    share(w)
    settings = lambda: json.load(open(f'{w.at("mac")}/.config/caio/config.json'))
    assert 'autostart on' in w.caio('doctor', far='mac').stdout
    for _ in range(2):
        r = w.caio('phone', '--autostart', 'on', far='mac')
        assert r.returncode == 0 and '自动连接' in r.stdout and settings()['autostart'] is True, r
    assert 'autostart on' not in w.caio('doctor', far='mac').stdout
    if MAC:
        assert subprocess.run(['plutil', '-lint', agent], capture_output=True).returncode == 0
        p = plistlib.load(open(agent, 'rb'))
        assert p['RunAtLoad'] and p['AbandonProcessGroup'] and p['ProgramArguments'] == [CAIO, 'background'], p
        command, env = p['ProgramArguments'], p['EnvironmentVariables']
    else:
        lines = open(table).read().split('\n')
        assert lines[:2] == ['# mine', '5 4 * * * backup 100%'] and len(lines) == 4 and lines[2].startswith('@reboot '), lines
        command, env = ['sh', '-c', lines[2][8:].replace('\\%', '%')], {}
    # The computer starts again: nothing runs, and nobody has opened a terminal.
    for pid in subprocess.run(['pgrep', '-f', 'caio share run hub$'], capture_output=True, text=True).stdout.split():
        if f'HOME={w.at("mac")} ' in subprocess.run(['ps', 'eww', '-p', pid], capture_output=True, text=True).stdout.replace('\n', ' '):
            os.kill(int(pid), 9)
    w.cut_connection('hub')
    status = f'{w.at("mac")}/.local/state/caio/share/r-hub.json'
    os.path.exists(status) and os.remove(status)
    subprocess.run(command, env={'PATH': '/usr/bin:/bin:/usr/sbin:/sbin', 'HOME': w.at('mac'), **env}, check=True, timeout=20)
    until(lambda: os.path.exists(status) and not json.load(open(status)).get('problem'), 'it does not connect', 20)
    # It follows the program when that moves, and goes without a trace.
    before = open(agent).read()
    with open(agent, 'w') as f:
        f.write(before.replace(CAIO, '/old/caio'))
    w.env['HOME'], home = w.at('mac'), w.env['HOME']
    Terminal.start(w)
    until(lambda: CAIO in open(agent).read(), 'the old program would be started')
    if not MAC:  # the line of an older version, which had everything in it
        w.key('q')
        w.wait('its end', lambda: '\n'.join(w.screen()), 'caio-ended')
        with open(table, 'w') as f:
            f.write('\n'.join(lines[:2]) + f"\n@reboot env PATH='/usr/bin' '{CAIO}' background >/dev/null 2>&1 # caio\n")
        w.tmux('send-keys', '-t', '=t:', f'clear; {shlex.quote(CAIO)}', 'Enter')
        until(lambda: open(table).read().split('\n') == lines, 'the old line stays')
    w.env['HOME'] = home
    r = w.caio('phone', '--autostart', 'off', far='mac')
    assert r.returncode == 0 and settings()['autostart'] is False, r
    assert not os.path.exists(agent) and open(table).read() == '# mine\n5 4 * * * backup 100%\n'
    for wrong in (['--autostart', 'maybe'], ['--autostart', 'on', '--lan'], ['hub', '--awake', 'on']):
        assert w.caio('phone', *wrong, far='mac').returncode, wrong


def test_relay_stay_awake(w):
    """While it is shared, the computer stays awake as long as it has power and the user wants that."""
    if not MAC:
        assert '不需要' in w.caio('phone', '--awake', 'on').stdout
        return
    log, mains = f'{w.home}/awake', f'{w.home}/mains'
    stub(f'{w.home}/bin/caffeinate', f'echo "on $*" >> {log}; trap "echo off >> {log}; exit" TERM; exec sleep 300')
    stub(f'{w.home}/bin/pmset', f'[ -e {mains} ] && echo "Now drawing from \'AC Power\'" || echo "Now drawing from \'Battery Power\'"')
    asked = lambda: open(log).read().count('on -i -w') if os.path.exists(log) else 0
    open(mains, 'w').close()
    share(w)
    time.sleep(1)
    assert asked() == 0, 'nobody has asked for it'
    assert '不会因为闲置而睡眠' in w.caio('phone', '--awake', 'on', far='mac').stdout
    until(lambda: asked() == 1, 'it may fall asleep', 13)
    os.remove(mains)
    time.sleep(11)
    open(mains, 'w').close()
    until(lambda: asked() == 2, 'it does not notice the power', 13)
    assert w.caio('phone', '--awake', 'off', far='mac').returncode == 0


def test_relay_stay_question(w):
    """Somebody who pairs a phone is asked once."""
    if not can_seal():
        return
    w.add('pass')
    port = free_port()
    w.settings('pass', web={'relay': True, 'listen': f'127.0.0.1:{port}'})
    table = cron(w, False)
    Terminal.start(w, f'{shlex.quote(CAIO)} phone pass --url https://127.0.0.1:{port}')
    screen = lambda: '\n'.join(w.screen())
    w.tmux('resize-window', '-t', '=t:', '-x', '150', '-y', '90')
    w.wait('the question', screen, '不用先打开 caio 吗', 30)
    w.type('y')
    w.key('Enter')
    if MAC:
        w.wait('the other one', screen, '不让电脑因为闲置而睡眠吗')
        w.key('Enter')
        w.wait('the answer', screen, '闲置时照常睡眠')
    w.wait('its end', screen, 'caio-ended')
    c = json.load(open(f'{w.home}/.config/caio/config.json'))
    assert c['autostart'] is True and (not MAC or c['awake'] is False), c
    assert os.path.exists(f'{w.home}/Library/LaunchAgents/io.github.skeletalknight.caio.plist' if MAC else table)
    w.tmux('send-keys', '-t', '=t:', f'clear; {shlex.quote(CAIO)} phone; echo caio-has-ended', 'Enter')
    w.wait('its end', screen, '(?m)^caio-has-ended')
    assert '吗？' not in screen(), 'it asks again'
