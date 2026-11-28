const {chromium} = require('../.qa/node_modules/playwright');
const assert = require('node:assert/strict');
const {execFileSync} = require('node:child_process');
const {randomBytes} = require('node:crypto');

(async () => {
  const username = 'together_' + randomBytes(8).toString('hex');
  const password = randomBytes(16).toString('hex');
  const browser = await chromium.launch({channel:'msedge',headless:true});
  const context = await browser.newContext(); const page = await context.newPage();
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  let cid, ruleID;
  try {
    await page.goto('http://localhost:8080');
    await page.getByRole('link',{name:'Is it just me?',exact:true}).click();
    await page.locator('#t-signin').waitFor({state:'visible'});
    await page.locator('#t-signin').click();await page.locator('#account-switch').click();
    await page.locator('#account-form [name=username]').fill(username);await page.locator('#account-password').fill(password);await page.locator('#account-submit').click();
    await page.locator('#concern-form').waitFor({state:'visible'});
    await page.locator('#concern-body').fill('x'.repeat(241));assert(await page.locator('#concern-submit').isDisabled());
    const body = 'Is it just me, or is asking for help intimidating? ' + username;
    await page.locator('#concern-body').fill(body);
    await page.locator('#concern-submit').click();
    await page.waitForURL(/\/is-it-just-me\/[0-9]+$/);cid=Number(new URL(page.url()).pathname.split('/').pop());
    await page.getByRole('heading',{name:body,exact:true}).waitFor();
    const response = await context.request.post('http://localhost:8080/api/rules',{data:{summary:'Helpful rule '+username,context:'Write down what you tried before asking a classmate for help.',category:'Academics',author_role:'New Student'}});
    assert.equal(response.status(),201);ruleID=(await response.json()).id;
    await page.locator('#concern-reply-body').fill('A short explanation plus this rule helped me.');
    await page.locator('#rule-picker summary').click();
    await page.locator('#helpful-rule-search').fill('Helpful rule '+username);
    await page.getByRole('button',{name:'Helpful rule '+username,exact:true}).click();
    assert.equal(await page.locator('#attached-rule-title').textContent(),'Helpful rule '+username);
    await page.locator('#concern-reply-submit').click();
    await page.getByText('Your reply was posted anonymously.',{exact:true}).waitFor();
    await page.locator('.linked-rule').waitFor();
    assert(await page.locator('#attached-rule').isHidden());
    await page.locator('#concern-reply-body').fill('You are definitely not the only one.');await page.locator('#concern-reply-submit').click();
    await page.getByText('You are definitely not the only one.',{exact:true}).waitFor();
    await page.reload();await page.locator('.linked-rule').waitFor();
    assert.equal(await page.locator('#t-replies .concern-reply').count(),2);
    for (const width of [390,768,1280]) {await page.setViewportSize({width,height:900});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth),`Overflow at ${width}`);}
    await page.locator('.linked-rule').click();await page.waitForURL(`http://localhost:8080/rules/${ruleID}`);await page.getByRole('heading',{name:'Helpful rule '+username,exact:true}).waitFor();
    const guest = await browser.newContext();const guestPage=await guest.newPage();guestPage.on('pageerror',e=>errors.push(e.message));
    await guestPage.goto(`http://localhost:8080/is-it-just-me/${cid}`);
    await guestPage.getByRole('button',{name:'Been there · 0',exact:true}).click();
    await guestPage.getByRole('button',{name:'Been there · 1',exact:true}).click();
    await guestPage.getByText('Acknowledged. You’re not the only one.',{exact:true}).waitFor();
    await guestPage.reload();const been=guestPage.getByRole('button',{name:'Been there · 1',exact:true});await been.waitFor();assert.equal(await been.getAttribute('aria-pressed'),'true');
    await guestPage.locator('#concern-reply-gate').waitFor({state:'visible'});assert(await guestPage.locator('#concern-reply-form').isHidden());
    await guestPage.locator('#t-back').click();await guestPage.getByRole('heading',{name:body,exact:true}).waitFor();
    assert(!(await guestPage.locator('#concern-list .meta').allTextContents()).some(text=>text.includes(username)));
    await guest.close();assert.deepEqual(errors,[]);
    console.log('PASS: navigation, guest sign-in gate, signup, concern posting/counter, helpful-rule search/selection, linked and text-only replies, direct links/reload, public Been there deduplication, mobile widths; no JavaScript errors');
  } finally {
    await browser.close();const statements=[];
    if(cid)statements.push(`DELETE FROM concerns WHERE id=${Number(cid)}`);
    if(ruleID)statements.push(`DELETE FROM rules WHERE id=${Number(ruleID)}`);
    statements.push(`DELETE FROM users WHERE username='${username}'`);
    execFileSync('docker',['compose','-p',process.env.COMPOSE_PROJECT_NAME||'neuhackathon2026','exec','-T','db','psql','-U','unwritten','-d','unwritten','-c',statements.join(';')],{stdio:'inherit'});
  }
})().catch(error=>{console.error(error);process.exitCode=1;});
