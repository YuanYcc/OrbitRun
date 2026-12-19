"""Agent preferences in the disposable OrbitRun dashboard."""
import re

from playwright.sync_api import Page, expect


def test_minimized_agent_survives_recycling(authenticated_page: Page) -> None:
    """Restore a minimized tool after a reload, then expand it again."""
    page = authenticated_page
    menu = page.locator('#agent-list [data-platform-menu="codex"]')
    compact = page.locator('.platform-compact [data-agent-id="codex"]')
    dialog = page.locator('#platform-dialog')

    menu.click()
    dialog.get_by_role("button", name="Minimize", exact=True).click()
    expect(compact).to_be_visible()

    menu.click()
    remove = dialog.get_by_role("button", name="Move to recycle bin", exact=True)
    remove.click()
    # The first click only opens the confirmation. The row must still exist.
    expect(compact).to_be_attached()
    remove.click()
    expect(dialog).to_be_hidden()
    expect(menu).to_have_count(0)

    page.reload()
    page.locator(".platform-toolbar").get_by_role(
        "button", name=re.compile(r"^Recycle bin")
    ).click()
    expect(menu).to_have_count(0)
    dialog.get_by_role("button", name=re.compile(r"^Restore Codex")).click()
    expect(compact).to_be_attached()
    page.keyboard.press("Escape")
    expect(compact).to_be_visible()
    menu.click()
    dialog.get_by_role("button", name="Expand", exact=True).click()
    expect(compact).to_have_count(0)
    expect(menu).to_be_visible()
