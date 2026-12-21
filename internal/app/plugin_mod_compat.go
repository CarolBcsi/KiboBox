package app

// modConfigCompatDescriptors 为包内未自带 config.ui.json、但在原版 AzurLua
// 管理器里有独立配置对话框的第三方模组提供等价的配置界面。
// 仅当模组包内没有 config.ui.json 时作为后备使用，模组自带描述符始终优先。
var modConfigCompatDescriptors = map[string]string{
	"uid.display": `{
		"schema": 1,
		"title": "UID 与玩家名称",
		"description": "仅修改本机界面显示，真实账号 UID、名称及复制功能仍由游戏提供；停用模组可还原。",
		"fields": [
			{
				"key": "mode",
				"type": "select",
				"group": "UID 显示",
				"label": "UID 显示模式",
				"description": "选择保留游戏原始 UID、隐藏 UID，或替换为本地显示的自定义数字。",
				"default": "hide",
				"options": [
					{ "label": "原始显示", "value": "original" },
					{ "label": "隐藏 UID", "value": "hide" },
					{ "label": "自定义 UID", "value": "custom" }
				]
			},
			{
				"key": "custom_uid",
				"type": "text",
				"label": "自定义 UID",
				"description": "1–20 位数字，保留前导零；仅「自定义 UID」模式生效，不会修改真实账号标识。",
				"default": "123456789",
				"max_length": 20,
				"when": { "mode": ["custom"] }
			},
			{
				"key": "name_enabled",
				"type": "checkbox",
				"group": "玩家名称",
				"label": "自定义玩家名称",
				"description": "开启后将本地显示的玩家名称替换为下方内容。",
				"default": false
			},
			{
				"key": "custom_name",
				"type": "text",
				"label": "显示名称",
				"description": "1–32 个字符，不能包含控制字符或尖括号；留空或无效时保留原名。",
				"default": "",
				"max_length": 32,
				"when": { "name_enabled": ["true"] }
			}
		],
		"actions": [
			{
				"id": "restore",
				"label": "恢复原始显示",
				"save_fields": false,
				"values": { "mode": "original", "name_enabled": "false" }
			}
		]
	}`,
}
