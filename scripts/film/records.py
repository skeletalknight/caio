"""Conversations as the three CLIs write them down, made from the blocks that actor.py draws.

A block is a list: its kind, then what it says.

    ["user", text]                          a message of the user
    ["say", text]                           an answer, in Markdown
    ["tool", name, argument, result]        a tool call; the result may be empty
    ["edit", file, [lines]]                 a change; its lines begin with "+", "-" or a space
    ["note", text]                          what only the screen shows
"""

import json
import os
import sqlite3
import time
import uuid

CLIS = 'claude', 'codex', 'agy'


def stamp(age=0, form='%Y-%m-%dT%H:%M:%S.000Z'):
    return time.strftime(form, time.gmtime(time.time() - age))


def claude(blocks):
    for kind, *rest in blocks:
        if kind == 'user':
            yield {'type': 'user', 'message': {'role': 'user', 'content': rest[0]}}
        elif kind == 'say':
            yield {'type': 'assistant', 'message': {'role': 'assistant', 'content': [{'type': 'text', 'text': rest[0]}]}}
        elif kind in ('tool', 'edit'):
            call = ('Edit', {'file_path': rest[0]}) if kind == 'edit' else (rest[0], {'command': rest[1]} if rest[0] == 'Bash' else {'file_path': rest[1]})
            yield {'type': 'assistant', 'message': {'role': 'assistant', 'content': [{'type': 'tool_use', 'id': uuid.uuid4().hex, 'name': call[0], 'input': call[1]}]}}


def codex(blocks):
    for kind, *rest in blocks:
        if kind in ('user', 'say'):
            role, form = ('user', 'input_text') if kind == 'user' else ('assistant', 'output_text')
            yield {'type': 'response_item', 'payload': {'type': 'message', 'role': role, 'content': [{'type': form, 'text': rest[0]}]}}


def agy(blocks):
    for kind, *rest in blocks:
        if kind == 'user':
            yield {'type': 'USER_INPUT', 'content': f'<USER_REQUEST>\n{rest[0]}\n</USER_REQUEST>'}
        elif kind == 'say':
            yield {'type': 'PLANNER_RESPONSE', 'content': rest[0]}


def path(home, cli, sid, cwd):
    if cli == 'claude':
        return f'{home}/.claude/projects/' + ''.join(c if c.isascii() and c.isalnum() else '-' for c in cwd) + f'/{sid}.jsonl'
    if cli == 'codex':
        return f'{home}/.codex/sessions/2027/01/01/rollout-2027-01-01T08-00-00-{sid}.jsonl'
    return f'{home}/.gemini/antigravity-cli/brain/{sid}/.system_generated/logs/transcript.jsonl'


def write(home, cli, sid, cwd, blocks, age=0):
    """Adds blocks to the record of a conversation."""
    file = path(home, cli, sid, cwd)
    os.makedirs(os.path.dirname(file), exist_ok=True)
    fresh, when = not os.path.exists(file), stamp(age)
    with open(file, 'a') as f:
        if fresh and cli == 'codex':
            f.write(json.dumps({'timestamp': when, 'type': 'session_meta', 'payload': {'id': sid}}) + '\n')
        for line in {'claude': claude, 'codex': codex, 'agy': agy}[cli](blocks):
            more = {'claude': {'sessionId': sid, 'timestamp': when, 'cwd': cwd}, 'codex': {'timestamp': when}, 'agy': {'status': 'DONE', 'created_at': stamp(age, '%Y-%m-%dT%H:%M:%SZ')}}[cli]
            f.write(json.dumps({**more, **line}, ensure_ascii=False, separators=(',', ':')) + '\n')


def enter(home, cli, sid, cwd, title, age=0):
    """Puts a conversation on the list of its CLI, as far as the CLI keeps one."""
    if cli == 'claude':
        with open(path(home, cli, sid, cwd), 'a') as f:
            f.write(json.dumps({'type': 'ai-title', 'sessionId': sid, 'aiTitle': title}, ensure_ascii=False, separators=(',', ':')) + '\n')
    elif cli == 'codex':
        with sqlite3.connect(f'{home}/.codex/state_5.sqlite') as db:
            db.execute('CREATE TABLE IF NOT EXISTS threads (id TEXT PRIMARY KEY, rollout_path TEXT, updated_at INTEGER, source TEXT, cwd TEXT, title TEXT, first_user_message TEXT, archived INTEGER)')
            db.execute('INSERT OR REPLACE INTO threads VALUES (?, ?, ?, ?, ?, ?, ?, 0)', (sid, path(home, cli, sid, cwd), int(time.time()) - age, 'cli', cwd, title, title))
        db.close()
    else:
        with sqlite3.connect(f'{home}/.gemini/antigravity-cli/conversation_summaries.db') as db:
            db.execute('CREATE TABLE IF NOT EXISTS conversation_summaries (conversation_id TEXT PRIMARY KEY, title TEXT, preview TEXT, workspace_uris TEXT, last_modified_time TEXT, status TEXT, parent_conversation_id TEXT, step_count INTEGER)')
            db.execute("INSERT OR REPLACE INTO conversation_summaries VALUES (?, ?, ?, ?, ?, 'CASCADE_RUN_STATUS_IDLE', '', 9)", (sid, title, title, json.dumps(['file://' + cwd]), stamp(age, '%Y-%m-%d %H:%M:%S+00:00')))
        db.close()
