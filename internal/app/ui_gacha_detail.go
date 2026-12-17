package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokubox/internal/data"
)

// gachaDetailModal 在抽卡页点击任意 5★/4★ 角色或灵子时弹出详情毛玻璃卡片。
func (a *nativeApp) gachaDetailModal() {
	openSig := a.gachaDetailOpenSignal()
	winSize := ui.Current().Size()
	panelW := func() float32 {
		if w := winSize.Get().Width; w > 0 {
			return min32(560, max32(w-64, 380))
		}
		return 560
	}
	panelMaxH := func() float32 {
		if h := winSize.Get().Height; h > 0 {
			return min32(620, max32(h-80, 360))
		}
		return 600
	}

	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		a.styleGlassDialogBackdrop(backdrop)
		panel.Style(
			s.Width(panelW), s.MaxWidth(560), s.MaxHeight(panelMaxH),
			s.Padding(0), s.Background(s.RGBA(0, 0, 0, 0)), s.BorderWidth(0),
		)
		panel.Children(func() {
			ui.Dynamic(func() {
				_ = a.rev.Get()
				if !openSig.Peek() {
					return
				}
				shell := ui.Column().Style(s.Width(s.Fill), s.MaxHeight(panelMaxH))
				a.applyGlassDialogSurface(shell, 18).Children(func() {
					if a.gachaState.detailKind == "hero" {
						a.gachaHeroDetailModalBody()
					} else {
						a.gachaSoulDetailModalBody()
					}
				})
			})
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

	// 头部
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(18, 20, 14, 20), s.Gap(14), s.Align(s.Center),
		s.BorderColor(a.pal.line), s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		if bmp := a.gachaItemBitmap("soul", a.gachaState.detailID); bmp != nil {
			ui.Image(bmp).Fit(ui.Cover).Style(s.Width(60), s.Height(60), s.Radius(12), s.NoShrink(true))
		} else {
			ui.Box().Style(
				s.Width(60), s.Height(60), s.Radius(12), s.NoShrink(true),
				s.Background(s.RGBA(142, 101, 218, 0.14)), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text("灵").Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(s.RGB(142, 101, 218)))
			})
		}
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Text(name).Style(s.FontSize(17), s.FontWeight(s.Bold))
				a.gachaStarPill(stars)
				if a.gachaState.detailPity > 0 {
					ui.Text(fmt.Sprintf("%d 抽获得", a.gachaState.detailPity)).Style(
						s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent),
						s.Padding(2, 8), s.Radius(999), s.Background(a.pal.accentSoft),
					)
				}
			})
			subParts := "灵子"
			if has && sd.Profession != "" {
				subParts += " · " + sd.Profession
			}
			if has && sd.RelatedHero != "" {
				subParts += " · 适配 " + sd.RelatedHero
			}
			ui.Text(subParts).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
		a.gachaModalCloseButton()
	})

	// 内容区
	ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20, 20, 20), s.Gap(14)).Children(func() {
			// 抽卡界面直接并排展示：基础 → 满级（100 级）
			if has && (sd.BaseHP > 0 || sd.BaseATK > 0 || sd.BaseDEF > 0 || sd.BaseSub > 0) {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text("基础 → 满级属性").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(a.pal.muted))
					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						if sd.BaseHP > 0 || sd.MaxHP > 0 {
							a.gachaRangeStatCell("生命", sd.BaseHP, sd.MaxHP)
						}
						if sd.BaseATK > 0 || sd.MaxATK > 0 {
							a.gachaRangeStatCell("攻击", sd.BaseATK, sd.MaxATK)
						}
						if sd.BaseDEF > 0 || sd.MaxDEF > 0 {
							a.gachaRangeStatCell("防御", sd.BaseDEF, sd.MaxDEF)
						}
						if sd.SubStatFmt != "" {
							label := sd.SubStatName
							if label == "" {
								label = "副属性"
							}
							a.gachaTextStatCell(label, sd.SubStatFmt)
						} else if sd.BaseSub > 0 || sd.MaxSub > 0 {
							label := sd.SubStatName
							if label == "" {
								label = "副属性"
							}
							a.gachaRangeStatCell(label, sd.BaseSub, sd.MaxSub)
						}
					})
				})
			}

			// 灵子技能效果（支持 1 阶 / 满阶切换）
			if has && (sd.SkillDescMin != "" || sd.SkillDescMax != "") {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Radius(12),
					s.Background(a.pal.surface), s.Gap(8),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						skTitle := sd.SkillName
						if skTitle == "" {
							skTitle = "灵子效果"
						}
						ui.Text(skTitle).Style(s.FontSize(13), s.FontWeight(s.Bold))
						ui.Box().Style(s.Grow(1))
						if sd.SkillDescMin != "" && sd.SkillDescMax != "" && sd.SkillDescMin != sd.SkillDescMax {
							ui.Row().Style(s.Background(a.pal.paper), s.Radius(8), s.Padding(2), s.Gap(2)).Children(func() {
								a.gachaRankToggle("1 阶", !a.gachaState.detailSoulMax, func() {
									a.gachaState.detailSoulMax = false
									a.invalidate()
								})
								a.gachaRankToggle("满阶", a.gachaState.detailSoulMax, func() {
									a.gachaState.detailSoulMax = true
									a.invalidate()
								})
							})
						}
					})
					desc := sd.SkillDescMin
					if a.gachaState.detailSoulMax && sd.SkillDescMax != "" {
						desc = sd.SkillDescMax
					}
					if desc == "" {
						desc = sd.SkillDescMax
					}
					a.codexBulletParagraphs(desc, a.pal.ink, 12)
				})
			} else {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Radius(12),
					s.Background(a.pal.surface), s.Gap(4),
				).Children(func() {
					ui.Text("详细数值与技能待补充").Style(s.FontSize(12), s.FontWeight(s.Semibold))
					ui.Text("该灵子为最新实装条目，待配表更新后将自动展示完整基础→满级面板与技能描述。").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				})
			}

			// 星脉密语
			if has && sd.Desc != "" {
				ui.Column().Style(
					s.Width(s.Fill), s.Padding(12, 14), s.Radius(12),
					s.Background(a.pal.paper), s.BorderColor(a.pal.line), s.BorderWidth(1),
					s.Gap(4),
				).Children(func() {
					ui.Text("星脉密语").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(a.pal.muted))
					ui.Text(sd.Desc).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.LineHeight(1.6))
				})
			}
		})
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

func (a *nativeApp) gachaRangeStatCell(label string, baseVal, maxVal int) {
	valText := fmt.Sprintf("%d", baseVal)
	if maxVal > 0 && maxVal != baseVal {
		valText = fmt.Sprintf("%d → %d", baseVal, maxVal)
	}
	a.gachaTextStatCell(label, valText)
}

func (a *nativeApp) gachaTextStatCell(label, valText string) {
	ui.Column().Style(
		s.Grow(1), s.Basis(0), s.MinWidth(0),
		s.Padding(8, 10), s.Radius(10),
		s.Background(a.pal.surface), s.Gap(2),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
		ui.Text(valText).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.NoWrap(true))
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
	bg := s.RGBA(0, 0, 0, 0)
	fg := a.pal.muted
	if active {
		bg = a.pal.accentSoft
		fg = a.pal.accent
	}
	b := motionButton().Style(
		s.Height(24), s.Padding(0, 10), s.Radius(6),
		s.Background(bg), s.Align(s.Center),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg), s.NoWrap(true))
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
