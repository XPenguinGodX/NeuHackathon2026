"""Check Is it just me? against a running Compose stack, cleaning its own data."""
import argparse
import http.cookiejar
import json
import subprocess
import urllib.error
import urllib.request
import uuid

parser = argparse.ArgumentParser()
parser.add_argument('--base', default='http://localhost:8080')
parser.add_argument('--project', default='neuhackathon2026')
parser.add_argument('--restart', action='store_true')
args = parser.parse_args()


def client():
    return urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))


owner, guest, second = client(), client(), client()


def call(path, data=None, expected=200, opener=owner, method=None, headers=None):
    request = urllib.request.Request(args.base + path, data=None if data is None else json.dumps(data).encode(),
                                    headers={'Content-Type': 'application/json', **(headers or {})}, method=method)
    try:
        response = opener.open(request, timeout=10)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        assert response.status == expected, (path, response.status, response.read())
        return json.load(response)


name = 'concern_' + uuid.uuid4().hex[:18]
password = uuid.uuid4().hex
rule_id = None
concern_ids = []
try:
    call('/api/concerns', {'body': 'Is it just me, or is Git confusing?'}, 401, opener=guest)
    call('/api/auth/signup', {'username': name, 'password': password}, 201)
    for body in (' ', 'abcd', 'a' * 241, 'line one\nline two'):
        call('/api/concerns', {'body': body}, 400)
    for i in range(22):
        concern = call('/api/concerns', {'body': f'Is it just me, or is this test concern {i}?'}, 201)
        assert not any(k in concern for k in ('owner_id', 'username'))
        concern_ids.append(concern['id'])
    cid = concern_ids[-1]
    first = call('/api/concerns', opener=guest)
    assert len(first['concerns']) == 20 and first['next_before']
    second_page = call('/api/concerns?before=' + str(first['next_before']), opener=guest)
    seen = [c['id'] for c in first['concerns'] + second_page['concerns']]
    assert seen[:22] == list(reversed(concern_ids))
    call('/api/concerns?before=nope', expected=400)
    call('/api/concerns/999999999', expected=404)
    signal = f'/api/signals/concerns/{cid}'
    assert call(signal, {'kind': 'been_there'}, opener=guest)['been_there'] == 1
    assert call(signal, {'kind': 'been_there'}, opener=guest)['been_there'] == 1
    assert call(f'/api/concerns/{cid}', opener=guest)['acknowledged'] is True
    assert call(f'/api/concerns/{cid}', opener=second)['acknowledged'] is False
    assert call(signal, {'kind': 'been_there'}, opener=second)['been_there'] == 2
    call(signal, {'kind': 'outdated'}, 400, opener=guest)
    call(signal, {'kind': 'been_there'}, 403, opener=guest, headers={'Origin': 'https://foreign.example'})
    call('/api/signals/concerns/999999999', {'kind': 'been_there'}, 404)
    rule = call('/api/rules', dict(summary='A temporary helpful rule', context='Write down what you tried before asking for help.', category='Academics', author_role='New Student', cohort=''), 201)
    rule_id = rule['id']
    replies = f'/api/concerns/{cid}/replies'
    call(replies, {'body': 'Guest cannot reply'}, 401, opener=guest)
    call(replies, {'body': ' '}, 400)
    call(replies, {'body': 'a' * 241}, 400)
    call(replies, {'body': 'Helpful advice', 'linked_rule_id': 999999999}, 400)
    call(replies, {'body': 'Helpful advice', 'linked_rule_id': -1}, 400)
    call(replies, {'body': 'Helpful advice', 'linked_rule_id': 'bad'}, 400)
    call('/api/concerns/999999999/replies', {'body': 'Missing parent'}, 404)
    for i in range(23):
        created = call(replies, {'body': f'Reassurance number {i}', 'linked_rule_id': rule_id if i == 22 else None}, 201)
        assert not any(k in created for k in ('owner_id', 'username'))
    page = call(replies, opener=guest)
    assert len(page['replies']) == 20 and page['next_before']
    linked = page['replies'][0]
    assert linked['linked_rule_id'] == rule_id and linked['rule_summary'] == rule['summary']
    assert page['replies'][1]['linked_rule_id'] is None and not page['replies'][1]['had_link']
    rest = call(replies + '?before=' + str(page['next_before']), opener=guest)
    assert len(rest['replies']) == 3 and rest['next_before'] == 0
    assert len(set(r['id'] for r in page['replies'] + rest['replies'])) == 23
    assert call(f'/api/concerns/{cid}')['reply_count'] == 23
    if args.restart:
        subprocess.run(['docker', 'compose', '-p', args.project, 'restart'], check=True)
        subprocess.run(['docker', 'compose', '-p', args.project, 'up', '-d', '--wait'], check=True)
        assert call(f'/api/concerns/{cid}', opener=guest)['been_there'] == 2
        assert call(f'/api/concerns/{cid}', opener=guest)['acknowledged'] is True
        assert call(replies)['replies'][0]['linked_rule_id'] == rule_id
    call(f'/api/rules/{rule_id}', method='DELETE')
    removed_link = call(replies)['replies'][0]
    assert removed_link['had_link'] and removed_link['linked_rule_id'] is None
    assert removed_link['body'] == 'Reassurance number 22'
    for path in ('/is-it-just-me', f'/is-it-just-me/{cid}'):
        with guest.open(args.base + path, timeout=10) as response:
            assert response.status == 200 and b'concern-body' in response.read()
    print('PASS: concerns, permissions, privacy, Been there deduplication, independent guests, concern/reply pagination, optional rule links, validation, deleted-rule fallback and direct pages')
finally:
    statements = []
    if concern_ids:
        statements.append('DELETE FROM concerns WHERE id IN (' + ','.join(str(int(i)) for i in concern_ids) + ')')
    if rule_id:
        statements.append(f'DELETE FROM rules WHERE id={int(rule_id)}')
    statements.append(f"DELETE FROM users WHERE username='{name}'")
    subprocess.run(['docker', 'compose', '-p', args.project, 'exec', '-T', 'db', 'psql', '-U', 'unwritten', '-d', 'unwritten', '-c', ';'.join(statements)], check=True)
