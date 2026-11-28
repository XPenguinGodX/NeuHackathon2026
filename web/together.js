'use strict';
const togetherID = /^\/is-it-just-me\/([1-9][0-9]*)$/.exec(location.pathname)?.[1] || null;
let concernCursor = 0, concernReplyCursor = 0, concernRequest = 0, concernReplyRequest = 0, ruleSearchRequest = 0;
let attachedRule = null, ruleSearchTimer;

function updateTogetherAccount() {
  document.querySelector('#concern-form').hidden = !currentAccount || !!togetherID;
  document.querySelector('#concern-gate').hidden = !!currentAccount || !!togetherID;
  document.querySelector('#concern-reply-form').hidden = !currentAccount;
  document.querySelector('#concern-reply-gate').hidden = !!currentAccount;
}
function concernCard(concern) {
  const article = element('article', undefined, 'rule concern'); article.dataset.concernId = concern.id;
  article.append(element('div', `Anonymous · ${new Date(concern.created_at).toLocaleDateString()}`, 'meta'));
  const heading = element('h3'); const link = element('a', concern.body); link.href = `/is-it-just-me/${concern.id}`; heading.append(link); article.append(heading);
  const actions = element('div', undefined, 'concern-actions');
  const been = element('button'); been.type = 'button';
  const reassurance = element('span',undefined,'been-there-note');
  function refresh() {
    been.textContent = `Been there · ${concern.been_there}`; been.setAttribute('aria-pressed', String(concern.acknowledged));
    reassurance.textContent = concern.been_there ? `${concern.been_there} ${concern.been_there === 1 ? 'person has' : 'people have'} been here too.` : '';
  }
  been.addEventListener('click', async () => {
    been.disabled = true;
    try {
      await visitorReady;
      const firstAcknowledgment = !concern.acknowledged;
      Object.assign(concern, await api(`/api/signals/concerns/${concern.id}`, {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({kind:'been_there'})}));
      refresh(); $('#t-status').textContent = 'Acknowledged. You’re not the only one.';
      if (firstAcknowledgment) animateNote(been, 'stamp-land');
    } catch (error) { $('#t-status').textContent = error.message; }
    finally { been.disabled = false; }
  });
  refresh(); actions.append(been);
  if (!togetherID) { const replies = element('a', `${concern.reply_count} ${concern.reply_count === 1 ? 'reply' : 'replies'} · Share what helped`); replies.href = `/is-it-just-me/${concern.id}#t-conversation`; actions.append(replies); }
  article.append(actions,reassurance); return article;
}
async function loadTogether(reset = true) {
  const number = ++concernRequest;
  $('#rule-workspace').hidden = true; $('#together-workspace').hidden = false;
  $('#together-link').setAttribute('aria-current','page');
  $('.hero .eyebrow').textContent = 'YOU DON’T HAVE TO FIGURE IT OUT ALONE.';
  $('.hero h1').textContent = 'Is it just me?';
  $('.hero p').textContent = 'The questions you almost didn’t ask. The moments someone else has lived through. Share yours, or pass along what helped.';
  $('.hero-note').textContent = 'Publicly anonymous. Anyone can read and say “Been there.” Sign in to post or reply.';
  $('aside .prompt-card .eyebrow').textContent = 'A LITTLE REASSURANCE';
  $('aside .prompt-card h2').textContent = 'Someone else has been there, too.';
  $('#prompt').textContent = 'Acknowledge an experience, offer a short reply, or link a campus rule that helped you.';
  $('#prompt-submit').textContent = 'Explore the rules';
  $('aside .how').replaceChildren(
    element('h3','Recognition, then a next step.'),
    element('p','Tap Been there when an experience feels familiar. There is no opposing vote.'),
    element('p','Keep replies short and kind. You can attach a campus rule that helped you, or simply offer reassurance.'),
    element('p','Posts and replies are publicly anonymous. Been there is counted per browser; switching browsers or clearing cookies allows another acknowledgment.')
  );
  document.title = 'Is it just me? • Unwritten';
  updateTogetherAccount(); $('#t-status').textContent = 'Loading…'; $('#t-retry').hidden = true; $('#t-more').disabled = true;
  if (reset) { concernCursor = 0; $('#concern-list').replaceChildren(); }
  try {
    await visitorReady;
    if (togetherID) {
      $('#t-back').hidden = false; $('#t-more').hidden = true;
      $('#t-heading').textContent = 'You’re not alone';
      const concern = await api(`/api/concerns/${togetherID}`);
      if (number !== concernRequest) return;
      const note = concernCard(concern);
      $('#concern-list').replaceChildren(note); $('#t-status').textContent = '';
      if (location.hash === '#just-shared') { animateNote(note,'note-arrival'); history.replaceState(null,'',location.pathname); }
      $('#t-conversation').hidden = false; $('#t-reply-count').textContent = `${concern.reply_count} ${concern.reply_count === 1 ? 'reply' : 'replies'}`;
      await loadConcernReplies(true);
    } else {
      const result = await api(`/api/concerns${concernCursor ? `?before=${concernCursor}` : ''}`);
      if (number !== concernRequest) return;
      $('#concern-list').append(...result.concerns.map(concernCard)); concernCursor = result.next_before;
      $('#t-more').hidden = !concernCursor;
      $('#t-status').textContent = $('#concern-list').children.length ? '' : 'Be the first to ask. Chances are, someone else has wondered too.';
    }
  } catch (error) {
    if (number !== concernRequest) return;
    $('#t-status').textContent = error.status === 404 ? 'This conversation is no longer available.' : error.message;
    $('#t-retry').hidden = error.status === 404;
  } finally { if (number === concernRequest) $('#t-more').disabled = false; }
}
function concernReplyCard(reply) {
  const article = element('article',undefined,'reply concern-reply');
  article.dataset.concernReplyId = reply.id;
  article.append(element('div',`Anonymous · ${new Date(reply.created_at).toLocaleDateString()}`,'reply-meta'),element('p',reply.body));
  if (reply.linked_rule_id) {
    const link = element('a',undefined,'linked-rule'); link.href = `/rules/${reply.linked_rule_id}`;
    link.append(element('span','A RULE THAT HELPED','eyebrow'),element('strong',reply.rule_summary)); article.append(link);
  } else if (reply.had_link) article.append(element('div','The linked rule is no longer available.','meta'));
  return article;
}
async function loadConcernReplies(reset = false) {
  const number = ++concernReplyRequest;
  if (reset) { concernReplyCursor = 0; $('#t-replies').replaceChildren(); }
  $('#t-reply-more').disabled = true; $('#t-reply-retry').hidden = true; $('#t-reply-status').textContent = 'Loading replies…';
  try {
    const result = await api(`/api/concerns/${togetherID}/replies${concernReplyCursor ? `?before=${concernReplyCursor}` : ''}`);
    if (number !== concernReplyRequest) return;
    $('#t-replies').append(...result.replies.map(concernReplyCard)); concernReplyCursor = result.next_before;
    $('#t-reply-more').hidden = !concernReplyCursor; $('#t-reply-status').textContent = $('#t-replies').children.length ? '' : 'No replies yet. Share a little reassurance or something that helped.';
  } catch (error) { if (number !== concernReplyRequest) return; $('#t-reply-status').textContent = error.message; $('#t-reply-retry').hidden = false; }
  finally { if (number === concernReplyRequest) $('#t-reply-more').disabled = false; }
}
function concernCounter(input, counter, button, min) {
  const count = Array.from(input.value.trim()).length;
  counter.textContent = `${count} / 240 characters`; input.setCustomValidity(count > 240 || (count > 0 && count < min) ? `Use ${min}–240 characters.` : ''); button.disabled = count < min || count > 240;
}
async function searchHelpfulRules() {
  const number = ++ruleSearchRequest; $('#rule-picker-status').textContent = 'Searching rules…';
  try {
    const result = await api(`/api/rules?${new URLSearchParams({q:$('#helpful-rule-search').value.trim(),sort:'helpful'})}`);
    if (number !== ruleSearchRequest) return;
    const buttons = result.slice(0,10).map(rule => {
      const button = element('button',rule.summary,'rule-choice'); button.type = 'button';
      button.addEventListener('click', () => {
        attachedRule = rule; $('#attached-rule-title').textContent = rule.summary; $('#attached-rule').hidden = false;
        $('#rule-picker-results').replaceChildren(); $('#rule-picker-status').textContent = ''; $('#rule-picker').open = false;
      }); return button;
    });
    $('#rule-picker-results').replaceChildren(...buttons); $('#rule-picker-status').textContent = buttons.length ? 'Choose a rule to attach. Refine your search to see other matches.' : 'No matching rules. Try another search.';
  } catch (error) { if (number === ruleSearchRequest) $('#rule-picker-status').textContent = error.message; }
}
document.querySelector('#concern-body').addEventListener('input',() => concernCounter($('#concern-body'),$('#concern-counter'),$('#concern-submit'),5));
document.querySelector('#concern-reply-body').addEventListener('input',() => concernCounter($('#concern-reply-body'),$('#concern-reply-counter'),$('#concern-reply-submit'),1));
document.querySelector('#t-signin').addEventListener('click',() => showAccount(() => $('#concern-body').focus()));
document.querySelector('#t-reply-signin').addEventListener('click',() => showAccount(() => $('#concern-reply-body').focus()));
document.querySelector('#t-more').addEventListener('click',() => loadTogether(false));
document.querySelector('#t-retry').addEventListener('click',() => loadTogether(concernCursor === 0));
document.querySelector('#t-reply-more').addEventListener('click',() => loadConcernReplies());
document.querySelector('#t-reply-retry').addEventListener('click',() => loadConcernReplies());
document.querySelector('#rule-picker').addEventListener('toggle',() => { if ($('#rule-picker').open) searchHelpfulRules(); });
document.querySelector('#helpful-rule-search').addEventListener('input',() => { ruleSearchRequest++;clearTimeout(ruleSearchTimer);ruleSearchTimer=setTimeout(searchHelpfulRules,250); });
document.querySelector('#remove-attached-rule').addEventListener('click',() => { attachedRule=null;$('#attached-rule').hidden=true; });
document.querySelector('#concern-form').addEventListener('submit',async event => {
  event.preventDefault(); $('#concern-submit').disabled = true; $('#t-status').textContent = 'Sharing…';
  try {
    const concern = await api('/api/concerns',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({body:$('#concern-body').value.trim()})});
    location.href = `/is-it-just-me/${concern.id}#just-shared`;
  } catch (error) {
    $('#t-status').textContent = error.message;
    if (error.status === 401) { currentAccount=null;updateAccount();showAccount(() => $('#concern-body').focus()); }
    concernCounter($('#concern-body'),$('#concern-counter'),$('#concern-submit'),5);
  }
});
document.querySelector('#concern-reply-form').addEventListener('submit',async event => {
  event.preventDefault(); $('#concern-reply-submit').disabled=true;$('#t-reply-status').textContent='Posting…';
  try {
    const savedReply = await api(`/api/concerns/${togetherID}/replies`,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({body:$('#concern-reply-body').value.trim(),linked_rule_id:attachedRule?.id || null})});
    event.target.reset();attachedRule=null;$('#attached-rule').hidden=true;$('#rule-picker').open=false;ruleSearchRequest++;
    await loadTogether();$('#t-reply-status').textContent='Your reply was posted anonymously.';
    animateNote(document.querySelector(`[data-concern-reply-id="${savedReply.id}"]`),'note-arrival');
  } catch (error) {
    $('#t-reply-status').textContent=error.message;
    if(error.status===401){currentAccount=null;updateAccount();showAccount(() => $('#concern-reply-body').focus());}
  } finally {concernCounter($('#concern-reply-body'),$('#concern-reply-counter'),$('#concern-reply-submit'),1);}
});
