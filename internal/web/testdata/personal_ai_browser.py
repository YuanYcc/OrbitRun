"""Offline test against the real desktop mux. No real users, credentials or providers."""
import json, os, sys
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright, expect

v=json.load(sys.stdin)
with sync_playwright() as p:
    browser=p.chromium.launch(executable_path=v["chrome"],headless=True,args=["--disable-gpu","--disable-dev-shm-usage","--disable-background-networking"])
    ctx=browser.new_context(viewport={"width":1120,"height":830},locale="zh-CN",service_workers="block")
    ctx.add_cookies([{"name":v["cookieName"],"value":v["cookie"],"url":v["base"],"httpOnly":True,"sameSite":"Strict"}])
    outbound=[];errors=[];posts=[]
    def route(r):
        if urlsplit(r.request.url).netloc!=urlsplit(v["base"]).netloc:
            outbound.append(r.request.url);return r.abort()
        if r.request.method=="POST":
            posts.append((urlsplit(r.request.url).path,r.request.post_data_json["action"]))
        r.continue_()
    ctx.route("**/*",route);pg=ctx.new_page();pg.on("pageerror",lambda exc:errors.append(str(exc)))
    pg.goto(v["base"]+"/personal-ai?lang=zh-CN");expect(pg.locator("#toggle")).to_have_text("开启个人规划")
    expect(pg.locator("#workspace")).to_be_hidden();pg.click("#toggle");expect(pg.locator("#stages select")).to_have_count(2)
    pg.locator("#importLabel").click()
    file=pg.locator("#modelFile")
    def upload(raw):
        file.set_input_files({"name":"fixture-proposal.json","mimeType":"application/json","buffer":raw.encode()})
    for raw in ['{"version":1,"steps":[],"prompt":"not sent anywhere"}','{"version":4,"version":1,"steps":[{"id":"s1","role":"review","contextTokens":1,"priority":1}]}']:
        upload(raw);expect(pg.locator("#notice")).to_contain_text("invalid_blueprint")
    upload('{"version":1,"steps":[{"id":"s1","role":"review","contextTokens":1,"priority":1}]}')
    expect(pg.locator('select[data-step="s1"]')).to_have_count(1)
    assert len(posts)==1, posts  # no untrusted model file has been sent anywhere
    pg.select_option("#kind","investigate");pg.locator("#importLabel").click()
    pg.locator('select[data-step="inspect"]').select_option(v["a"]);pg.locator('select[data-step="verify"]').select_option(v["b"])
    pg.click("#preview");expect(pg.locator("#results .stage")).to_have_count(2)
    expect(pg.locator("#adopt")).to_be_disabled();expect(pg.locator("#stage")).to_be_disabled()
    pg.check("#ack");expect(pg.locator("#stage")).to_be_enabled();expect(pg.locator("#adopt")).to_be_disabled();pg.click("#stage")
    expect(pg.locator("#results")).to_contain_text("已保存指定的离线草稿队列");expect(pg.locator("#results")).to_contain_text("尚未运行")
    expect(pg.locator("#results")).to_contain_text("你指定的草稿: codex / test-account / model-1 / test-scope")
    expect(pg.locator("#results")).to_contain_text("未知")
    assert len(pg.locator("#stages option").all())==0
    if v["evidence"]:pg.screenshot(path=os.path.join(v["evidence"],"desktop-offline-zh-CN.png"),full_page=True)
    for lang,title in [("ja","パーソナル AI プラン"),("ko","개인 AI 계획"),("en","Personal AI planner"),("zh-CN","个人 AI 规划")]:
        pg.select_option("#language",lang);expect(pg.locator("#title")).to_have_text(title)
    pg.set_viewport_size({"width":360,"height":800});assert pg.evaluate("document.documentElement.scrollWidth<=innerWidth")
    if v["evidence"]:pg.screenshot(path=os.path.join(v["evidence"],"narrow-zh-CN.png"),full_page=True)
    pg.click("#toggle");expect(pg.locator("#workspace")).to_be_hidden();ctx.close();browser.close()
    assert not outbound and not errors, (outbound,errors)
    # Rendering a saved plan reads its Away status, including after language changes.
    assert all(path == "/api/v1/personal-ai" for path, _ in posts), posts
    actions = [action for _, action in posts]
    assert actions[:3] == ["enable", "create", "away-status"], actions
    assert actions[-1] == "disable", actions
    assert [a for a in actions[2:-1] if a != "away-status"] == ["stage-offline"], actions
    print("Authenticated desktop UI: four locales, fixed-choice offline queue, acknowledgement gate, no launch, no external requests, 360px layout")
