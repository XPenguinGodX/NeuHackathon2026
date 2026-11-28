'use strict';
const $ = s => document.querySelector(s);
let category = '', requestNumber = 0;
const mine = location.pathname === '/my-rules';
const together = location.pathname === '/is-it-just-me' || /^\/is-it-just-me\/[1-9][0-9]*$/.test(location.pathname);
const detailID = /^\/rules\/([1-9][0-9]*)$/.exec(location.pathname)?.[1] || null;
let replyCursor = 0, replyRequest = 0;
const replySelections = new Map();
let currentAccount = null, authMode = 'login', afterSignin = null, editingRule = null, deletingRule = null;
const selections = new Map();
async function api(path, options = {}) {
  const response = await fetch(path, {credentials: 'same-origin', ...options});
  const data = await response.json();
  if (!response.ok) { const error = new Error(data.error || 'Something went wrong. Please try again.'); error.status = response.status; throw error; }
  return data;
}
function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}
function animateNote(node, className) {
  if (!node || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  node.classList.remove(className);
  void node.offsetWidth;
  node.classList.add(className);
  node.addEventListener('animationend', () => node.classList.remove(className), {once:true});
}
function applyVoteAppearance(node, helpful, outdated, current, badgeContainer) {
  const worn = outdated > current;
  node.classList.toggle('voted-outdated', worn);
  node.classList.toggle('voted-up', helpful > 0 && !worn);
  let badge = node.voteStateBadge;
  if (!badge) {
    badge = element('span', undefined, 'vote-state');
    node.voteStateBadge = badge; badgeContainer.append(badge);
  }
  badge.hidden = !worn && helpful === 0;
  badge.textContent = worn ? 'May be outdated' : '★ Community pick';
}
function card(rule) {
  const article = element('article', undefined, 'rule');
  article.dataset.category = rule.category;
  article.dataset.ruleId = rule.id;
  const tags = element('div', undefined, 'tags');
  tags.append(element('span', rule.category, 'category'), element('span', rule.author_role, 'tag'));
  if (rule.cohort) tags.append(element('span', `Cohort ${rule.cohort}`, 'tag'));
  if (rule.is_sample) tags.append(element('span', 'Sample note', 'tag sample'));
  applyVoteAppearance(article, rule.helpful, rule.outdated, rule.true, tags);
  const heading = element('h3');
  const link = element('a', rule.summary); link.href = `/rules/${rule.id}`; heading.append(link);
  article.append(tags, heading, element('p', rule.context));
  article.append(element('div', [rule.location, rule.course, new Date(rule.created_at).toLocaleDateString()].filter(Boolean).join(' · '), 'meta'));
  const actions = element('div', undefined, 'reactions');
  const own = selections.get(rule.id) || {};
  for (const [kind, label] of [['helpful', 'Saved My Life'], ['true', 'Still True'], ['outdated', 'Outdated']]) {
    const button = element('button', `${label} · ${rule[kind]}`);
    button.type = 'button';
    button.setAttribute('aria-pressed', String(kind === 'helpful' ? !!own.helpful : own.freshness === kind));
    button.addEventListener('click', async () => {
      const buttons = actions.querySelectorAll('button'); buttons.forEach(b => b.disabled = true);
      try {
        await visitorReady;
        await api(`/api/signals/${rule.id}`, {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({kind})});
        if (kind === 'helpful') own.helpful = true; else own.freshness = kind;
        selections.set(rule.id, own);
        const updated = await api(`/api/rules/${rule.id}`);
        const replacement = card(updated); article.replaceWith(replacement);
        animateNote(replacement.querySelector('.reactions'), 'ink-pop');
        $('#status').textContent = 'Reaction saved.';
      } catch (error) { $('#status').textContent = error.message; buttons.forEach(b => b.disabled = false); }
    });
    actions.append(button);
  }
  actions.append(element('span', rule.true + rule.outdated === 0 ? 'Freshness unconfirmed' : rule.outdated > rule.true ? 'May need an update' : 'Community checked', 'freshness'));
  article.append(actions);
  if (!detailID) {
    const conversation = element('div', undefined, 'reply-preview');
    const total = rule.reply_count || 0;
    const view = element('a', total > 2 ? `View all ${total} replies` : total ? `${total} ${total === 1 ? 'reply' : 'replies'} · Join the conversation` : 'Be the first to reply');
    view.href = `/rules/${rule.id}#conversation`;
    if (total) conversation.append(element('h4', `${total} ${total === 1 ? 'reply' : 'replies'}`));
    for (const reply of rule.replies || []) conversation.append(replyCard(reply));
    conversation.append(view); article.append(conversation);
  }
  if (mine && currentAccount) {
    const controls = element('div', undefined, 'owner-actions');
    const edit = element('button', 'Edit rule'); edit.type = 'button';
    edit.addEventListener('click', () => openRuleForm(rule));
    const remove = element('button', 'Delete rule', 'danger'); remove.type = 'button';
    remove.addEventListener('click', () => {
      deletingRule = rule;
      $('#delete-summary').textContent = rule.summary;
      $('#delete-status').textContent = '';
      $('#delete-dialog').showModal();
    });
    controls.append(edit, remove); article.append(controls);
  }
  return article;
}
async function load() {
  if (together) { await loadTogether(); return; }
  const number = ++requestNumber;
  if (detailID) { await loadDetail(number); return; }
  if (mine && !currentAccount) {
    $('#feed').replaceChildren(); $('#count').textContent = ''; $('#status').textContent = '';
    $('#retry').hidden = true; $('#account-gate').hidden = false; return;
  }
  $('#account-gate').hidden = true;
  $('#status').textContent = 'Loading field notes…'; $('#retry').hidden = true;
  try {
    const params = new URLSearchParams({q:$('#search').value.trim(), category, sort:$('#sort').value});
    if (mine) params.set('mine', 'true');
    const rules = await api(`/api/rules?${params}`);
    if (number !== requestNumber) return;
    $('#feed').replaceChildren(...rules.map(card));
    $('#count').textContent = `${rules.length} ${rules.length === 1 ? 'note' : 'notes'}`;
    $('#status').textContent = rules.length ? '' : mine ? 'No rules found. Share a rule, or clear your filters.' : 'No notes yet. Try another search, or share the first rule.';
  } catch (error) {
    if (number !== requestNumber) return;
    if (mine && error.status === 401) { currentAccount = null; updateAccount(); $('#feed').replaceChildren(); $('#account-gate').hidden = false; }
    $('#status').textContent = error.message; $('#retry').hidden = false;
  }
}
let timer;
$('#search').addEventListener('input', () => { clearTimeout(timer); timer = setTimeout(load, 250); });
$('#sort').addEventListener('change', load); $('#retry').addEventListener('click', load);
document.querySelectorAll('[data-category]').forEach(button => button.addEventListener('click', () => {
  category = button.dataset.category;
  document.querySelectorAll('[data-category]').forEach(b => b.setAttribute('aria-pressed', String(b === button))); load();
}));
function openRuleForm(rule = null) {
  if (!currentAccount) { showAccount(() => openRuleForm(rule)); return; }
  editingRule = rule; $('#rule-form').reset(); $('#form-status').textContent = '';
  $('#submission h2').textContent = rule ? 'Update your unwritten rule.' : 'What’s your unwritten rule?';
  $('#publish').textContent = rule ? 'Save changes' : 'Post your rule';
  if (rule) for (const name of ['summary','context','category','location','course','author_role','cohort']) $('#rule-form').elements[name].value = rule[name];
  $('#submission').showModal();
}
$('#open-form').addEventListener('click', () => openRuleForm()); $('#prompt-submit').addEventListener('click', () => { if (together) location.href='/'; else openRuleForm(); });
$('#close-form').addEventListener('click', () => $('#submission').close());
$('#rule-form').addEventListener('submit', async event => {
  event.preventDefault(); $('#publish').disabled = true; $('#form-status').textContent = 'Posting…';
  try {
    const data = Object.fromEntries(new FormData(event.target));
    const wasEditing = !!editingRule;
    const savedRule = await api(editingRule ? `/api/rules/${editingRule.id}` : '/api/rules', {method:editingRule ? 'PUT' : 'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data)});
    event.target.reset(); $('#form-status').textContent = ''; $('#submission').close();
    $('#search').value = ''; category = ''; $('#sort').value = 'new';
    document.querySelectorAll('[data-category]').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.category === '')));
    editingRule = null;
    await load(); $('#status').textContent = wasEditing ? 'Your rule has been updated.' : 'Your rule is on the board. You can edit or delete it from My Rules.';
    animateNote(document.querySelector(`[data-rule-id="${savedRule.id}"]`), 'note-arrival');
  } catch (error) {
    $('#form-status').textContent = error.message;
    if (error.status === 401) {
      currentAccount = null; updateAccount(); $('#submission').close();
      showAccount(() => { $('#submission').showModal(); });
    }
  }
  finally { $('#publish').disabled = false; }
});
const visitorReady = api('/api/prompts').then(p => { $('#prompt').textContent = p.text; }).catch(() => {});
function updateAccount() {
  const boardLink = document.querySelector('nav a[href="/"]');
  if (!mine && !together && !detailID) boardLink.setAttribute('aria-current','page');
  if(together) updateTogetherAccount();
  $('#account-button').textContent = currentAccount ? 'Sign out' : 'Sign in';
  $('#my-rules-link').setAttribute('aria-current', mine ? 'page' : 'false');
  if (mine) { $('#feed-title').textContent = 'My Rules'; document.title = 'My Rules • Unwritten'; }
  $('#reply-form').hidden = !currentAccount;
  $('#reply-gate').hidden = !!currentAccount;
}
function showAccount(next = null) {
  afterSignin = next; $('#account-status').textContent = ''; $('#account-dialog').showModal();
}
$('#gate-signin').addEventListener('click', () => showAccount());
$('#close-account').addEventListener('click', () => $('#account-dialog').close());
$('#account-switch').addEventListener('click', () => {
  authMode = authMode === 'login' ? 'signup' : 'login';
  $('#account-title').textContent = authMode === 'signup' ? 'Keep your rules yours.' : 'Welcome back.';
  $('#account-copy').textContent = authMode === 'signup' ? 'Create a private account to post, edit, and delete your own rules. Your username is never shown on the board.' : 'Sign in to manage your rules. Your username stays private.';
  $('#account-submit').textContent = authMode === 'signup' ? 'Create account' : 'Sign in';
  $('#account-switch').textContent = authMode === 'signup' ? 'Already have an account? Sign in' : 'New here? Create an account';
  $('#account-password').autocomplete = authMode === 'signup' ? 'new-password' : 'current-password';
  $('#account-status').textContent = '';
});
$('#account-button').addEventListener('click', async () => {
  if (!currentAccount) { showAccount(); return; }
  $('#account-button').disabled = true;
  try {
    await api('/api/auth/logout', {method:'POST',headers:{'Content-Type':'application/json'},body:'{}'});
    currentAccount = null; updateAccount(); await load(); $('#status').textContent = 'Signed out. You can still browse and vote.';
  } catch (error) { $('#status').textContent = error.message; }
  finally { $('#account-button').disabled = false; }
});
$('#account-form').addEventListener('submit', async event => {
  event.preventDefault(); $('#account-submit').disabled = true; $('#account-switch').disabled = true;
  $('#account-status').textContent = authMode === 'signup' ? 'Creating your account…' : 'Signing in…';
  try {
    currentAccount = await api(`/api/auth/${authMode}`, {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(Object.fromEntries(new FormData(event.target)))});
    event.target.reset(); $('#account-dialog').close(); updateAccount(); await load();
    const next = afterSignin; afterSignin = null; if (next) next();
  } catch (error) { $('#account-status').textContent = error.message; }
  finally { $('#account-submit').disabled = false; $('#account-switch').disabled = false; }
});
$('#cancel-delete').addEventListener('click', () => $('#delete-dialog').close());
$('#delete-form').addEventListener('submit', async event => {
  event.preventDefault(); if (!deletingRule) return;
  $('#confirm-delete').disabled = true; $('#delete-status').textContent = 'Deleting…';
  try {
    await api(`/api/rules/${deletingRule.id}`, {method:'DELETE'});
    deletingRule = null; $('#delete-dialog').close(); await load(); $('#status').textContent = 'Your rule was deleted.';
  } catch (error) {
    $('#delete-status').textContent = error.message;
    if (error.status === 401) { currentAccount = null; updateAccount(); $('#delete-dialog').close(); await load(); showAccount(); }
  } finally { $('#confirm-delete').disabled = false; }
});
async function initialize() {
  $('#open-form').disabled = true; $('#prompt-submit').disabled = true; $('#account-button').disabled = true;
  try { currentAccount = (await api('/api/auth/me')).user; }
  catch (error) { $('#status').textContent = 'Could not check your account. You can still browse and vote.'; }
  finally { $('#open-form').disabled = false; $('#prompt-submit').disabled = false; $('#account-button').disabled = false; }
  updateAccount(); await load();
}
function replyCard(reply) {
  const article = element('article', undefined, 'reply'); article.dataset.replyId = reply.id;
  if (reply.different_perspective) article.classList.add('is-perspective');
  article.append(element('div', `Anonymous · ${new Date(reply.created_at).toLocaleDateString()}`, 'reply-meta'), element('p', reply.body));
  if (reply.different_perspective) article.querySelector('.reply-meta').append(element('span', 'Different perspective', 'perspective-tag'));
  const actions = element('div', undefined, 'reply-actions');
  const buttons = new Map();
  function refresh() {
    applyVoteAppearance(article, reply.upvotes, reply.outdated, reply.upvotes, article.querySelector('.reply-meta'));
    for (const [kind, button] of buttons) {
      button.textContent = `${kind === 'upvote' ? 'Upvote' : 'Outdated'} · ${kind === 'upvote' ? reply.upvotes : reply.outdated}`;
      button.setAttribute('aria-pressed', String(replySelections.get(reply.id) === kind));
    }
  }
  for (const kind of ['upvote', 'outdated']) {
    const button = element('button'); button.type = 'button'; buttons.set(kind, button);
    button.addEventListener('click', async () => {
      buttons.forEach(b => b.disabled = true);
      try {
        await visitorReady;
        const result = await api(`/api/signals/replies/${reply.id}`, {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({kind})});
        reply.upvotes = result.upvotes; reply.outdated = result.outdated; replySelections.set(reply.id, kind); refresh();
        animateNote(button, 'ink-pop');
        $(detailID ? '#reply-status' : '#status').textContent = 'Reply reaction saved.';
      } catch (error) { $(detailID ? '#reply-status' : '#status').textContent = error.message; }
      finally { buttons.forEach(b => b.disabled = false); }
    });
    actions.append(button);
  }
  refresh(); article.append(actions); return article;
}
async function loadDetail(number) {
  $('#detail-navigation').hidden = false;
  $('.toolbar').hidden = true; $('.categories').hidden = true; $('.sample-note').hidden = true;
  $('#feed-title').textContent = 'The unwritten rule'; $('#count').textContent = '';
  $('#status').textContent = 'Loading rule…'; $('#retry').hidden = true;
  try {
    const rule = await api(`/api/rules/${detailID}`);
    if (number !== requestNumber) return;
    document.title = `${rule.summary} • Unwritten`;
    $('#feed').replaceChildren(card(rule)); $('#conversation').hidden = false;
    $('#reply-total').textContent = `${rule.reply_count} ${rule.reply_count === 1 ? 'reply' : 'replies'}`;
    $('#status').textContent = ''; await loadReplies(true);
  } catch (error) {
    if (number !== requestNumber) return;
    $('#feed').replaceChildren(); $('#conversation').hidden = true;
    $('#status').textContent = error.status === 404 ? 'This rule is no longer here. It may have been deleted.' : error.message;
    $('#retry').hidden = error.status === 404;
  }
}
async function loadReplies(reset = false) {
  const number = ++replyRequest;
  if (reset) { replyCursor = 0; $('#reply-list').replaceChildren(); }
  $('#reply-more').disabled = true; $('#reply-retry').hidden = true;
  $('#reply-status').textContent = 'Loading replies…';
  try {
    const result = await api(`/api/rules/${detailID}/replies${replyCursor ? `?before=${replyCursor}` : ''}`);
    if (number !== replyRequest) return;
    $('#reply-list').append(...result.replies.map(replyCard));
    replyCursor = result.next_before; $('#reply-more').hidden = !replyCursor;
    $('#reply-status').textContent = $('#reply-list').children.length ? '' : 'No replies yet. What would you add?';
  } catch (error) { if (number !== replyRequest) return; $('#reply-status').textContent = error.message; $('#reply-retry').hidden = false; }
  finally { if (number === replyRequest) $('#reply-more').disabled = false; }
}
$('#reply-more').addEventListener('click', () => loadReplies());
$('#reply-retry').addEventListener('click', () => loadReplies());
$('#reply-signin').addEventListener('click', () => showAccount(() => $('#reply-body').focus()));
function updateReplyCounter() {
  const count = Array.from($('#reply-body').value).length;
  $('#reply-counter').textContent = `${count} / 240 characters`;
  $('#reply-body').setCustomValidity(count > 240 ? 'Keep your reply to 240 characters.' : '');
  $('#reply-submit').disabled = count > 240 || !$('#reply-body').value.trim();
}
$('#reply-body').addEventListener('input', updateReplyCounter);
$('#reply-form').addEventListener('submit', async event => {
  event.preventDefault(); $('#reply-submit').disabled = true; $('#reply-status').textContent = 'Posting reply…';
  try {
    const savedReply = await api(`/api/rules/${detailID}/replies`, {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({body:$('#reply-body').value.trim(), different_perspective:$('#reply-perspective').checked})});
    $('#reply-form').reset(); await load(); $('#reply-status').textContent = 'Your reply was posted anonymously.';
    animateNote(document.querySelector(`[data-reply-id="${savedReply.id}"]`), 'note-arrival');
  } catch (error) {
    $('#reply-status').textContent = error.message;
    if (error.status === 401) { currentAccount = null; updateAccount(); showAccount(() => $('#reply-body').focus()); }
  } finally { updateReplyCounter(); }
});
updateReplyCounter();
initialize();
