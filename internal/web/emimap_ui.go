// SPDX-License-Identifier: AGPL-3.0-only

package web

// The dashboard supports live language changes. Use the same translations for
// first paint and subsequent renders, without ever serializing the link itself.
type emimapLabels struct {
	Title, On, Off                       string
	Summary, ReadOnly                    string
	Pending, Unavailable, Unsaved, Retry string
}

var emimapLocales = map[string]emimapLabels{
	"en": {
		Title: "Local access", On: "Allowed", Off: "Off",
		Summary:  "Share quota and queue summaries and accept manual reservations. Tasks never run through this link. Also confirm in EMIMAP.",
		ReadOnly: "Share quota summaries only. The experimental queue is off. Also confirm in EMIMAP.",
		Pending:  "Saving…", Unavailable: "Local access unavailable. Check desktop profile permissions and restart OrbitRun.",
		Unsaved: "Could not confirm the saved permission. Check the current setting.", Retry: "Check again",
	},
	"zh-CN": {
		Title: "本机授权", On: "已允许", Off: "未允许",
		Summary:  "允许读取配额和队列摘要、提交手动预约。不会执行任务，另需在 EMIMAP 确认。",
		ReadOnly: "仅允许读取配额摘要。实验队列已关闭，另需在 EMIMAP 确认。",
		Pending:  "保存中…", Unavailable: "暂时无法授权，请检查桌面资料目录的访问权限并重启 OrbitRun。",
		Unsaved: "未能确认授权是否已保存，请核对当前状态。", Retry: "重新检查",
	},
	"zh-TW": {
		Title: "本機授權", On: "已允許", Off: "未允許",
		Summary:  "允許讀取配額和佇列摘要、提交手動預約。不會執行任務，另需在 EMIMAP 確認。",
		ReadOnly: "僅允許讀取配額摘要。實驗佇列已關閉，另需在 EMIMAP 確認。",
		Pending:  "儲存中…", Unavailable: "暫時無法授權，請檢查桌面資料夾的存取權限並重新啟動 OrbitRun。",
		Unsaved: "無法確認是否已儲存授權，請核對目前狀態。", Retry: "重新檢查",
	},
	"ja": {
		Title: "ローカルアクセス", On: "許可済み", Off: "オフ",
		Summary:  "利用枠とキューの概要を共有し、手動予約を受け付けます。タスクは実行されません。EMIMAP 側の確認も必要です。",
		ReadOnly: "利用枠の概要のみ共有します。試験版キューは無効です。EMIMAP 側の確認も必要です。",
		Pending:  "保存中…", Unavailable: "ローカルアクセスを利用できません。プロファイルの権限を確認し、OrbitRun を再起動してください。",
		Unsaved: "権限の保存を確認できません。現在の設定を確認してください。", Retry: "再確認",
	},
}

func (h *Handler) emimapDashboard(data map[string]any) {
	if !h.desktopUI || h.emimap == nil {
		return
	}
	enabled, available := h.emimap.enabled()
	locale, _ := data["UILocale"].(string)
	text, ok := emimapLocales[locale]
	if !ok {
		text = emimapLocales["en"]
	}
	data["EMIMAP"] = map[string]any{
		"Enabled": enabled, "Available": available, "Text": text, "Catalog": emimapLocales,
	}
}
