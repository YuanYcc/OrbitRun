"""E2E tests for password change functionality.

4 tests covering modal, success flow, wrong current password, and mismatch.
"""
import pytest
from playwright.sync_api import Page, expect

from page_objects.dashboard_page import DashboardPage

BASE_URL = "http://localhost:19211"
USERNAME = "admin"
PASSWORD = "testpass123"


class TestPassword:
    """Password change modal tests."""

    def test_password_section_opens(self, dashboard_page: Page) -> None:
        """Navigating to settings General tab should show the password section."""
        dash = DashboardPage(dashboard_page)
        dash.open_password_modal()

        expect(dashboard_page.locator("#panel-general")).to_be_visible()
        expect(dashboard_page.locator("#settings-current-password")).to_be_visible()
        expect(dashboard_page.locator("#settings-new-password")).to_be_visible()
        expect(dashboard_page.locator("#settings-confirm-password")).to_be_visible()
        expect(dashboard_page.locator("#password-save-btn")).to_be_visible()

        dash.close_password_modal()

    def test_password_change_success_requires_relogin(
        self, dashboard_page: Page
    ) -> None:
        """Successful password change should invalidate session and require re-login.

        After changing password, we restore the original password to avoid
        breaking other tests.
        """
        dash = DashboardPage(dashboard_page)
        new_password = "newpass456789"

        def change_and_wait(current: str, replacement: str) -> None:
            dash.open_password_modal()
            with dashboard_page.expect_response("**/api/password") as changed:
                dash.change_password(current, replacement, replacement)
            assert changed.value.status == 200
            # The feedback element belongs to the page being navigated away
            # from. Wait for the redirect itself before inspecting the DOM.
            dashboard_page.wait_for_url(f"{BASE_URL}/login", timeout=10000)
            expect(dashboard_page.locator("#username")).to_be_visible()

        change_and_wait(PASSWORD, new_password)
        # Visiting a protected page again must still require a fresh login.
        dashboard_page.goto(f"{BASE_URL}/")
        dashboard_page.wait_for_url(f"{BASE_URL}/login", timeout=10000)
        dashboard_page.fill("#username", USERNAME)
        dashboard_page.fill("#password", new_password)
        dashboard_page.click("button.login-button")
        dashboard_page.wait_for_url(f"{BASE_URL}/", timeout=10000)
        change_and_wait(new_password, PASSWORD)

    def test_wrong_current_password(self, dashboard_page: Page) -> None:
        """Using a wrong current password should be rejected by the server.

        The server returns 401 for wrong current password. authFetch()
        intercepts the 401 and triggers a redirect to /login, but since the
        session cookie is still valid, /login redirects back to /. The page
        reloads and the error message is lost.

        We verify the server rejected the request by intercepting the API
        response status code directly.
        """
        dash = DashboardPage(dashboard_page)
        dash.open_password_modal()

        dashboard_page.fill("#settings-current-password", "wrongcurrent")
        dashboard_page.fill("#settings-new-password", "newpass123")
        dashboard_page.fill("#settings-confirm-password", "newpass123")

        # Intercept the API response to check the server returned 401
        with dashboard_page.expect_response("**/api/password") as response_info:
            dashboard_page.click("#password-save-btn")

        response = response_info.value
        assert response.status == 401, (
            f"Expected 401 for wrong current password, got {response.status}"
        )

    def test_password_mismatch(self, dashboard_page: Page) -> None:
        """New password and confirm password mismatch should show an error."""
        dash = DashboardPage(dashboard_page)
        dash.open_password_modal()
        dash.change_password(PASSWORD, "newpass123", "differentpass456")
        feedback = dashboard_page.locator("#settings-password-feedback")
        expect(feedback).to_be_visible()
        expect(feedback).to_contain_text("do not match")
