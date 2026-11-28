"""Integration checks against a running Compose stack; removes its own test rule."""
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
parser.add_argument('--restart', action='store_true', help='Also verify persistence across a Compose restart')
args = parser.parse_args()


def client():
    return urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))


browser = client()


def call(path, data=None, expected=200, opener=browser, method=None, headers=None):
    request = urllib.request.Request(args.base + path,
                                    data=None if data is None else json.dumps(data).encode(),
                                    headers={'Content-Type': 'application/json', **(headers or {})}, method=method)
    try:
        response = opener.open(request, timeout=10)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        assert response.status == expected, (path, response.status, response.read())
        return json.load(response)


rule_id = None
username = 'smoke_' + uuid.uuid4().hex[:20]
other_username = 'smoke_' + uuid.uuid4().hex[:20]
password = uuid.uuid4().hex
guest = client()
other = client()
try:
    assert call('/healthz')['status'] == 'ready'
    assert call('/api/prompts')['text']
    call('/api/rules', opener=guest)
    payload = dict(summary='Smoke check ' + uuid.uuid4().hex,
                   context='Integration test rule; automatically removed after verification.',
                   category='Academics', author_role='Upperclassman', cohort='40',
                   location='Test location', course='Test course')
    call('/api/rules', payload, 401, opener=guest)
    call('/api/rules?mine=true', expected=401, opener=guest)
    assert call('/api/auth/me', opener=guest)['user'] is None
    call('/api/auth/signup', {'username': username, 'password': 'short'}, 400)
    call('/api/auth/signup', {'username': username, 'password': password}, 201)
    call('/api/auth/signup', {'username': username, 'password': password}, 409, opener=other)
    assert call('/api/auth/me')['user']['username'] == username
    created = call('/api/rules', payload, 201)
    rule_id = created['id']
    assert not created['is_sample']
    assert created['author_role'] == 'Upperclassman' and created['cohort'] == '40'
    assert [r['id'] for r in call('/api/rules?mine=true')] == [rule_id]
    assert not any(key in created for key in ('owner_id', 'username', 'password_hash'))
    call('/api/auth/signup', {'username': other_username, 'password': password}, 201, opener=other)
    assert call('/api/rules?mine=true', opener=other) == []
    call(f'/api/rules/{rule_id}', payload, 404, opener=other, method='PUT')
    call(f'/api/rules/{rule_id}', expected=404, opener=other, method='DELETE')
    call(f'/api/rules/{rule_id}', payload, 401, opener=guest, method='PUT')
    call(f'/api/rules/{rule_id}', expected=401, opener=guest, method='DELETE')
    call(f'/api/rules/{rule_id}', {**payload, 'context': 'Edited by the owner for the integration check.'}, method='PUT')
    assert call(f'/api/rules/{rule_id}')['context'].startswith('Edited by the owner')
    call('/api/rules', payload, 403, headers={'Origin': 'https://foreign.example'})
    call(f'/api/rules/{rule_id}', expected=403, method='DELETE', headers={'Sec-Fetch-Site': 'cross-site'})
    assert call('/api/rules?q=' + payload['summary'].split()[-1])[0]['id'] == rule_id
    assert all(r['category'] == 'Academics' for r in call('/api/rules?category=Academics'))
    assert call('/api/rules?sort=new')[0]['id'] == rule_id
    call('/api/rules?sort=fresh')
    call('/api/rules?sort=invalid', expected=400)
    call('/api/rules', {**payload, 'author_role': 'Verified Staff'}, 400)
    call('/api/rules', {**payload, 'summary': ' '}, 400)
    call('/api/rules/999999999', expected=404)
    path = f'/api/signals/{rule_id}'
    call(path, {'kind': 'helpful'}, opener=guest)
    call(path, {'kind': 'helpful'}, opener=guest)
    call(path, {'kind': 'true'}, opener=guest)
    call(path, {'kind': 'outdated'}, opener=guest)
    updated = call(f'/api/rules/{rule_id}')
    assert (updated['helpful'], updated['true'], updated['outdated']) == (1, 0, 1)
    call(path, {'kind': 'helpful'}, opener=client())
    assert call(f'/api/rules/{rule_id}')['helpful'] == 2
    call(path, {'kind': 'invalid'}, 400)
    call('/api/signals/999999999', {'kind': 'true'}, 404)
    replies_path = f'/api/rules/{rule_id}/replies'
    call(replies_path, {'body': 'A guest cannot post a reply.'}, 401, opener=guest)
    for body in (' ', 'a' * 241, 'First line\nSecond line'):
        call(replies_path, {'body': body}, 400)
    call('/api/rules/999999999/replies', {'body': 'Missing parent rule'}, 404)
    call('/api/rules/999999999/replies', expected=404)
    call(replies_path + '?before=invalid', expected=400)
    call(replies_path, {'body': 'Another view', 'different_perspective': 'yes'}, 400)
    posted_replies = []
    for number in range(25):
        body = '\U0001f600' * 240 if number == 0 else f'Short reply number {number}'
        data = {'body': body}
        if number == 24:
            data['different_perspective'] = True
        reply = call(replies_path, data, 201)
        assert reply['different_perspective'] is (number == 24)
        assert not any(key in reply for key in ('username', 'owner_id', 'author_id'))
        posted_replies.append(reply)
    latest = posted_replies[-1]['id']
    first_page = call(replies_path, opener=guest)
    assert len(first_page['replies']) == 20 and first_page['next_before']
    second_page = call(replies_path + '?before=' + str(first_page['next_before']), opener=guest)
    assert len(second_page['replies']) == 5 and second_page['next_before'] == 0
    all_ids = [r['id'] for r in first_page['replies'] + second_page['replies']]
    assert all_ids == [r['id'] for r in reversed(posted_replies)]
    preview = call(f'/api/rules/{rule_id}')
    assert preview['reply_count'] == 25 and len(preview['replies']) == 2
    assert preview['replies'][0]['id'] == latest
    assert preview['replies'][0]['different_perspective'] is True
    assert preview['replies'][1]['different_perspective'] is False
    assert first_page['replies'][0]['different_perspective'] is True
    feed_preview = next(r for r in call('/api/rules?sort=new') if r['id'] == rule_id)
    assert feed_preview['reply_count'] == 25 and len(feed_preview['replies']) == 2
    assert feed_preview['replies'][0]['different_perspective'] is True
    reply_vote_path = f'/api/signals/replies/{latest}'
    call(reply_vote_path, {'kind': 'upvote'}, opener=guest)
    assert call(reply_vote_path, {'kind': 'upvote'}, opener=guest)['upvotes'] == 1
    changed = call(reply_vote_path, {'kind': 'outdated'}, opener=guest)
    assert (changed['upvotes'], changed['outdated']) == (0, 1)
    independent = call(reply_vote_path, {'kind': 'upvote'}, opener=other)
    assert (independent['upvotes'], independent['outdated']) == (1, 1)
    call(reply_vote_path, {'kind': 'true'}, 400)
    call(reply_vote_path, {'kind': 'upvote'}, 403, headers={'Origin': 'https://foreign.example'})
    call('/api/signals/replies/999999999', {'kind': 'upvote'}, 404)
    unchanged_parent = call(f'/api/rules/{rule_id}')
    assert (unchanged_parent['helpful'], unchanged_parent['true'], unchanged_parent['outdated']) == (2, 0, 1)
    if args.restart:
        subprocess.run(['docker', 'compose', '-p', args.project, 'restart'], check=True)
        subprocess.run(['docker', 'compose', '-p', args.project, 'up', '-d', '--wait'], check=True)
        persisted = call(f'/api/rules/{rule_id}')
        assert persisted['summary'] == payload['summary']
        assert (persisted['helpful'], persisted['true'], persisted['outdated']) == (2, 0, 1)
        assert call('/api/auth/me')['user']['username'] == username
        assert persisted['reply_count'] == 25
        assert persisted['replies'][0]['different_perspective'] is True
        assert (persisted['replies'][0]['upvotes'], persisted['replies'][0]['outdated']) == (1, 1)
        call(path, {'kind': 'helpful'}, opener=guest)
        assert call(f'/api/rules/{rule_id}')['helpful'] == 2
    with browser.open(args.base, timeout=10) as response:
        assert response.status == 200 and b'The survival board' in response.read()
    with browser.open(args.base + '/my-rules', timeout=10) as response:
        assert response.status == 200 and b'My Rules' in response.read()
    with browser.open(args.base + f'/rules/{rule_id}', timeout=10) as response:
        assert response.status == 200 and b'Add a short reply' in response.read()
    jar = next(h.cookiejar for h in browser.handlers if isinstance(h, urllib.request.HTTPCookieProcessor))
    old_cookie = next(c.value for c in jar if c.name == 'campus_session')
    call('/api/auth/logout', {})
    assert call('/api/auth/me')['user'] is None
    assert call('/api/auth/me', opener=client(), headers={'Cookie': 'campus_session=' + old_cookie})['user'] is None
    call('/api/rules', payload, 401)
    call('/api/auth/login', {'username': username, 'password': 'incorrect-password'}, 401)
    call('/api/auth/login', {'username': username, 'password': password})
    assert call('/api/auth/me')['user']['username'] == username
    call(f'/api/rules/{rule_id}', method='DELETE')
    call(f'/api/rules/{rule_id}', expected=404, opener=guest)
    call(replies_path, expected=404, opener=guest)
    call(reply_vote_path, {'kind': 'upvote'}, 404, opener=guest)
    assert call('/api/rules?mine=true') == []
    print('PASS: accounts, ownership, public votes, feed, replies, Unicode length validation, pagination, previews, privacy, vote deduplication/replacement, independent visitors, CSRF, cascade deletion')
finally:
    if rule_id is not None:
        subprocess.run(['docker', 'compose', '-p', args.project, 'exec', '-T', 'db',
                        'psql', '-U', 'unwritten', '-d', 'unwritten', '-c',
                        f'DELETE FROM rules WHERE id={int(rule_id)}'], check=True)
    subprocess.run(['docker', 'compose', '-p', args.project, 'exec', '-T', 'db',
                    'psql', '-U', 'unwritten', '-d', 'unwritten', '-c',
                    f"DELETE FROM users WHERE username IN ('{username}','{other_username}')"], check=True)
