package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokubox/internal/data"
)

func (a *nativeApp) gachaDetailPanelSize(kind string) (float32, float32) {
	targetW, targetH := float32(436), float32(560)
	if kind == "hero" {
		targetW, targetH = 540, 620
	}
	if a.win != nil {
		w, h := a.win.ContentSize()
		if w > 0 {
			targetW = min32(targetW, max32(float32(w)-64, 360))
		}
		if h > 0 {
			targetH = min32(targetH, max32(float32(h)-72, 360))
		}
	}
	return targetW, targetH
}

// gachaDetailModal 在抽卡页点击任意 5★/4★ 角色或灵子时弹出详情毛玻璃卡片。
// 挂在根视图 a.rev 之外并使用 anchoredDialog，实现「从点击行飞出展开、关闭缩回原位」且切阶/切页绝不闪烁。
func (a *nativeApp) gachaDetailModal() {
	winSize := ui.Current().Size()
	panelW := func() float32 {
		target := float32(436)
		if a.gachaState.detailKind == "hero" {
			target = 540
		}
		if w := winSize.Get().Width; w > 0 {
			return min32(target, max32(w-64, 360))
		}
		return target
	}
	panelH := func() float32 {
		target := float32(560)
		if a.gachaState.detailKind == "hero" {
			target = 620
		}
		if h := winSize.Get().Height; h > 0 {
			return min32(target, max32(h-72, 360))
		}
		return target
	}

	a.anchoredDialog(a.gachaDetailOpenSignal(), &a.gachaState.detailGrow, 18, panelW, panelH, func(content ui.Element) {
		content.Children(func() {
			if a.gachaState.detailKind == "hero" {
				a.gachaHeroDetailModalBody()
			} else {
				a.gachaSoulDetailModalBody()
			}
		})
	})
}

func (a *nativeApp) gachaSoulDetailModalBody() {
	codex := data.LoadCodex()
	sd, has := codex.Soul(a.gachaState.detailID)
	name := a.gachaState.detailName
	stars := a.gachaState.detailStars
	if has {
		if sd.Name != "" {
			name = sd.Name
		}
		if sd.Stars > 0 {
			stars = sd.Stars
		}
	}

	// 游戏原版风格头部：左侧拍立得相框 + 灵子名称与菱形星级 + 关闭按钮
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(18, 20, 14, 20), s.Gap(12),
		s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(13)).Children(func() {
			if bmp := a.gachaItemBitmap("soul", a.gachaState.detailID); bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(s.Width(62), s.Height(62), s.Radius(12), s.NoShrink(true))
			} else {
				ui.Box().Style(
					s.Width(62), s.Height(62), s.Radius(12), s.NoShrink(true),
					s.Background(s.RGBA(142, 101, 218, 0.14)), s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("灵").Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(s.RGB(142, 101, 218)))
				})
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(name).Style(s.FontSize(18), s.FontWeight(s.Bold))
					if a.gachaState.detailPity > 0 {
						ui.Text(fmt.Sprintf("%d 抽获得", a.gachaState.detailPity)).Style(
							s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent),
							s.Padding(2, 8), s.Radius(999), s.Background(a.pal.accentSoft), s.NoWrap(true),
						)
					}
				})
				// 菱形星级 + 适配角色
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					a.soulDiamondStars(stars)
					if has && sd.RelatedHero != "" {
						ui.Text("适配 "+sd.RelatedHero).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
					}
				})
			})
			a.gachaModalCloseButton()
		})

		// 等级概览条（复刻游戏 Lv.90 / MAX 节奏）
		if has && (sd.BaseHP > 0 || sd.MaxHP > 0) {
			maxTagBg := s.RGBA(77, 146, 231, 0.14)
			maxTagFg := s.Hex("#2b7cd3")
			if a.dark {
				maxTagBg = s.RGBA(96, 165, 250, 0.18)
				maxTagFg = s.Hex("#60a5fa")
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text("Lv.1").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(a.pal.muted))
				ui.Text("→").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				ui.Text("Lv.90").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				ui.Box().Style(s.Grow(1))
				ui.Text("MAX 90").Style(
					s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(maxTagFg),
					s.Padding(2, 8), s.Radius(6), s.Background(maxTagBg),
				)
			})
		}
	})

	// 内容区
	ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(14, 20, 20, 20), s.Gap(14)).Children(func() {
			// 4 行全宽条纹属性栏（与游戏右侧灵子面板 1:1 对齐）
			if has && (sd.BaseHP > 0 || sd.BaseATK > 0 || sd.BaseDEF > 0 || sd.BaseSub > 0 || sd.SubStatFmt != "") {
				ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
					rowIdx := 0
					if sd.BaseHP > 0 || sd.MaxHP > 0 {
						a.soulStatStrip("生命", fmt.Sprint(sd.BaseHP), fmt.Sprint(sd.MaxHP), rowIdx)
						rowIdx++
					}
					if sd.BaseATK > 0 || sd.MaxATK > 0 {
						a.soulStatStrip("攻击", fmt.Sprint(sd.BaseATK), fmt.Sprint(sd.MaxATK), rowIdx)
						rowIdx++
					}
					if sd.BaseDEF > 0 || sd.MaxDEF > 0 {
						a.soulStatStrip("防御", fmt.Sprint(sd.BaseDEF), fmt.Sprint(sd.MaxDEF), rowIdx)
						rowIdx++
					}
					subLabel := sd.SubStatName
					if subLabel == "" {
						subLabel = "副属性"
					}
					if sd.SubStatFmt != "" {
						parts := strings.Split(sd.SubStatFmt, "→")
						if len(parts) == 2 {
							a.soulStatStrip(subLabel, strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), rowIdx)
						} else {
							a.soulStatStrip(subLabel, "", sd.SubStatFmt, rowIdx)
						}
					} else if sd.BaseSub > 0 || sd.MaxSub > 0 {
						a.soulStatStrip(subLabel, fmt.Sprint(sd.BaseSub), fmt.Sprint(sd.MaxSub), rowIdx)
					}
				})
			}

			// 灵子技能效果区（复刻游戏原版：星标 + 技能名 + Lv.1/满阶 切换 + 职业限定柔绿横条 + 星海蓝数值高亮）
			if has && (sd.SkillDescMin != "" || sd.SkillDescMax != "") {
				ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
					// 技能抬头行
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
						starBg := s.Hex("#fef3c7")
						starFg := s.Hex("#d97706")
						if a.dark {
							starBg = s.RGBA(245, 158, 11, 0.20)
							starFg = s.Hex("#fbbf24")
						}
						ui.Box().Style(
							s.Width(20), s.Height(20), s.Radius(6), s.Background(starBg),
							s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						).Children(func() {
							ui.Text("✦").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(starFg))
						})
						skTitle := sd.SkillName
						if skTitle == "" {
							skTitle = "灵子效果"
						}
						ui.Text(skTitle).Style(s.FontSize(14), s.FontWeight(s.Bold))
						ui.Box().Style(s.Grow(1))
						if sd.SkillDescMin != "" && sd.SkillDescMax != "" && sd.SkillDescMin != sd.SkillDescMax {
							ui.Row().Style(
								s.Background(a.pal.surface), s.Radius(999), s.Padding(2), s.Gap(2),
								s.BorderWidth(1), s.BorderColor(a.pal.line),
							).Children(func() {
								a.gachaRankToggle("Lv.1", !a.gachaState.detailSoulMax, func() {
									a.gachaState.detailSoulMax = false
									a.invalidate()
								})
								a.gachaRankToggle("满阶", a.gachaState.detailSoulMax, func() {
									a.gachaState.detailSoulMax = true
									a.invalidate()
								})
							})
						} else {
							ui.Text("Lv.1").Style(
								s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(a.pal.muted),
								s.Padding(2, 9), s.Radius(999), s.Background(a.pal.surface),
							)
						}
					})

					// 职业限定横条：「以下效果对 [猛攻] 生效」
					if sd.Profession != "" {
						profBg := s.Hex("#e7f3ee")
						profFg := s.Hex("#2d6a52")
						if a.dark {
							profBg = s.RGBA(16, 185, 129, 0.16)
							profFg = s.Hex("#6ee7b7")
						}
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(6, 11), s.Radius(8),
							s.Background(profBg), s.Align(s.Center), s.Gap(6),
						).Children(func() {
							ui.Text("✦").Style(s.FontSize(11), s.TextColor(profFg))
							ui.Text(fmt.Sprintf("以下效果对 [%s] 生效", sd.Profession)).Style(
								s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(profFg),
							)
						})
					}

					// 技能正文（游戏同款星海蓝高亮数值倍率）
					desc := sd.SkillDescMin
					if a.gachaState.detailSoulMax && sd.SkillDescMax != "" {
						desc = sd.SkillDescMax
					}
					if desc == "" {
						desc = sd.SkillDescMax
					}
					numBlue := s.Hex("#2b7cd3")
					if a.dark {
						numBlue = s.Hex("#60a5fa")
					}
					ui.Box().Style(s.Width(s.Fill), s.Padding(2, 2, 0, 2)).Children(func() {
						a.codexRichTextColored(desc, a.pal.ink, a.pal.ink, numBlue, 12.5)
					})
				})
			} else {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Radius(11),
					s.Background(a.pal.surface), s.Gap(4),
				).Children(func() {
					ui.Text("详细数值与技能待补充").Style(s.FontSize(12), s.FontWeight(s.Semibold))
					ui.Text("该灵子为最新实装条目，待配表更新后将自动展示完整 Lv.1 → Lv.90 面板与技能描述。").Style(
						s.FontSize(11.5), s.TextColor(a.pal.muted), s.LineHeight(1.55),
					)
				})
			}

			// 底部星脉密语：柔和分割线 + 静谧引言，去掉多余嵌套框
			if has && sd.Desc != "" {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line))
				ui.Text(sd.Desc).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.65))
			}
		})
	})
}

// soulDiamondStars 复刻游戏灵子星级的菱形星标（✦✦✦✦✦）。
func (a *nativeApp) soulDiamondStars(stars int) {
	if stars <= 0 {
		return
	}
	col := s.Hex("#8b5cf6")
	if stars >= 5 {
		col = s.Hex("#4d92e7")
		if a.dark {
			col = s.Hex("#60a5fa")
		}
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
		for i := 0; i < stars; i++ {
			ui.Text("✦").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(col))
		}
	})
}

// soulStatStrip 渲染游戏原版风格的全宽属性条：左侧属性名，右侧 基础 → 满级（Lv.90 加粗高亮）。
func (a *nativeApp) soulStatStrip(label, baseVal, maxVal string, idx int) {
	rowBg := s.RGBA(110, 130, 165, 0.08)
	if idx%2 == 1 {
		rowBg = s.RGBA(110, 130, 165, 0.04)
	}
	if a.dark {
		rowBg = s.RGBA(255, 255, 255, 0.06)
		if idx%2 == 1 {
			rowBg = s.RGBA(255, 255, 255, 0.03)
		}
	}
	dotCol := s.Hex("#7a8da8")
	if idx == 3 {
		dotCol = s.Hex("#4d92e7")
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(7, 12), s.Radius(8),
		s.Background(rowBg), s.Align(s.Center), s.Gap(8),
	).Children(func() {
		ui.Box().Style(s.Width(5), s.Height(5), s.Radius(999), s.Background(dotCol), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(a.pal.ink))
		ui.Box().Style(s.Grow(1))
		if baseVal != "" && maxVal != "" && baseVal != maxVal {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Text(baseVal).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Text("→").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Text(maxVal).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
			})
		} else {
			val := maxVal
			if val == "" {
				val = baseVal
			}
			ui.Text(val).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
		}
	})
}

func (a *nativeApp) gachaHeroDetailModalBody() {
	codex := data.LoadCodex()
	hd, has := codex.Hero(a.gachaState.detailID)
	name := a.gachaState.detailName
	stars := a.gachaState.detailStars
	if has {
		if hd.Name != "" {
			name = hd.Name
		}
		if hd.Stars > 0 {
			stars = hd.Stars
		}
	}

	// 检查用户当前是否拥有该角色（读取真实等级与命座）
	var owned bool
	var lv, grade int
	if a.inventory != nil {
		idStr := fmt.Sprint(a.gachaState.detailID)
		for _, oh := range a.inventory.Heroes {
			if oh.ID == idStr {
				owned = true
				lv = oh.Level
				grade = oh.Grade
				break
			}
		}
	}

	// 头部
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(18, 20, 14, 20), s.Gap(14), s.Align(s.Center),
		s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		if bmp := a.gachaItemBitmap("hero", a.gachaState.detailID); bmp != nil {
			ui.Image(bmp).Fit(ui.Cover).Style(s.Width(56), s.Height(56), s.Radius(14), s.NoShrink(true))
		} else {
			ui.Box().Style(
				s.Width(56), s.Height(56), s.Radius(14), s.NoShrink(true),
				s.Background(s.RGBA(205, 134, 24, 0.16)), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text("角").Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.RGB(205, 134, 24)))
			})
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Text(name).Style(s.FontSize(17), s.FontWeight(s.Bold))
				a.gachaStarPill(stars)
				if owned {
					ui.Text(fmt.Sprintf("Lv %d · %d命", lv, grade)).Style(
						s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink),
						s.Padding(2, 8), s.Radius(999), s.Background(a.pal.surface),
					)
				}
				if a.gachaState.detailPity > 0 {
					ui.Text(fmt.Sprintf("%d 抽获得", a.gachaState.detailPity)).Style(
						s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent),
						s.Padding(2, 8), s.Radius(999), s.Background(a.pal.accentSoft),
					)
				}
			})
			sub := "角色"
			if has {
				if hd.Element != "" {
					sub += " · " + hd.Element
				}
				if hd.Profession != "" {
					sub += " · " + hd.Profession
				}
				if hd.Weapon != "" {
					sub += " · " + hd.Weapon
				}
			}
			ui.Text(sub).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		// 一键跳至「我的角色」页看立绘与推荐配装
		heroIDStr := fmt.Sprint(a.gachaState.detailID)
		jump := motionButton().Style(
			s.Height(30), s.Padding(0, 11), s.Radius(8),
			s.Background(a.pal.accentSoft), s.Align(s.Center), s.NoShrink(true),
		).Children(func() {
			ui.Text("查看配装 ›").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true))
		})
		jump.OnClick(func() {
			a.closeGachaItemDetail()
			a.selectHero(heroIDStr)
			a.setPage(nativePageHeroes)
		})
		a.gachaModalCloseButton()
	})

	// 弹窗内分页条：定弦 / 技能 / 档案
	if has {
		tabs := []string{"定弦", "技能", "档案"}
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 20, 0, 20)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(3), s.Radius(10), s.Gap(2),
				s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
			).Children(func() {
				for i, label := range tabs {
					idx := i
					active := a.gachaState.detailHeroTab == idx
					fg := a.pal.muted
					weight := s.Medium
					if active {
						fg = a.pal.accent
						weight = s.Semibold
					}
					b := ui.ButtonBase().Style(
						s.Grow(1), s.Basis(0), s.MinWidth(0),
						s.Height(26), s.Radius(7),
						s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						if active {
							a.selectionPill("gacha-hero-tab", 7, a.pal.paper, selectionPillMotion,
								s.ZIndex(0), s.Shadow(pillIndicatorShadow)).Key("pill")
						}
						ui.Text(label).Style(
							s.FontSize(11.5), s.FontWeight(weight), s.TextColor(fg),
							s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
						)
					})
					b.OnClick(func() {
						if a.gachaState.detailHeroTab != idx {
							a.gachaState.detailHeroTab = idx
							a.invalidate()
						}
					})
				}
			})
		})
	}

	// 内容区
	ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(14, 20, 20, 20), s.Gap(11)).Children(func() {
			if !has {
				ui.Text("暂未收录该角色的详细档案。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				return
			}
			switch a.gachaState.detailHeroTab {
			case 1:
				if len(hd.Skills) == 0 {
					ui.Text("暂未收录该角色的技能说明。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
					return
				}
				skIdx := a.gachaState.detailSkillTab
				if skIdx < 0 || skIdx >= len(hd.Skills) {
					skIdx = 0
				}
				a.heroSkillSelectorBar(hd.Skills, skIdx, "gacha-hero-skill", func(next int) {
					a.gachaState.detailSkillTab = next
					a.invalidate()
				}, false)
				a.heroSkillDetailCard(hd.Skills[skIdx], skIdx+1, len(hd.Skills), false)
			case 2:
				if hd.Quote != "" {
					ui.Row().Style(
						s.Width(s.Fill), s.Radius(11), s.Overflow(s.Clip),
						s.Background(a.pal.accentSoft), s.Align(s.Stretch),
					).Children(func() {
						ui.Box().Style(s.Width(3.5), s.NoShrink(true), s.Background(a.pal.accent))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(10, 13), s.Gap(3)).Children(func() {
							ui.Text("角色寄语").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
							ui.Text("「"+hd.Quote+"」").Style(s.FontSize(12), s.TextColor(a.pal.ink), s.LineHeight(1.55))
						})
					})
				}
				if hd.Intro != "" {
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(12, 14), s.Radius(11),
						s.Background(a.pal.surface), s.Gap(5),
					).Children(func() {
						ui.Text("角色介绍").Style(s.FontSize(12), s.FontWeight(s.Bold))
						ui.Text(hd.Intro).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.65))
					})
				}
			default:
				if len(hd.Constellations) == 0 {
					ui.Text("暂未收录该角色的 1~6 命原文。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
					return
				}
				for _, c := range hd.Constellations {
					a.heroConstellationCard(c, owned && c.Rank <= grade, false)
				}
			}
		})
	})
}

func (a *nativeApp) gachaStarPill(stars int) {
	if stars <= 0 {
		return
	}
	bg := s.RGBA(142, 101, 218, 0.14)
	fg := s.RGB(122, 82, 200)
	if stars >= 5 {
		bg = s.RGBA(235, 168, 40, 0.16)
		fg = s.RGB(185, 114, 14)
	}
	ui.Text(fmt.Sprintf("%d★", stars)).Style(
		s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(fg),
		s.Padding(1, 7), s.Radius(999), s.Background(bg),
	)
}

func (a *nativeApp) gachaRankToggle(label string, active bool, onClick func()) {
	fg := a.pal.muted
	if active {
		fg = a.pal.ink
	}
	b := ui.ButtonBase().Style(
		s.Height(22), s.Padding(0, 10), s.Radius(999),
		s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		if active {
			a.selectionPill("gacha-soul-rank", 999, a.pal.paper, selectionPillMotion,
				s.ZIndex(0), s.Shadow(pillIndicatorShadow)).Key("pill")
		}
		ui.Text(label).Style(
			s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg),
			s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
		)
	})
	if onClick != nil {
		b.OnClick(onClick)
	}
}

func (a *nativeApp) gachaModalCloseButton() {
	btn := motionButton().Style(
		s.Width(30), s.Height(30), s.Radius(8), s.NoShrink(true),
		s.Background(a.pal.surface), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(a.pal.hover)),
	).Children(func() {
		ui.Text("×").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
	})
	btn.OnClick(func() {
		a.closeGachaItemDetail()
	})
}
