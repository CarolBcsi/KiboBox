package app

import (
	"fmt"
	"regexp"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokubox/internal/data"
)

// codexHighlightRe 匹配游戏机制文案中的专有名词（「...」）与数值倍率（如 591%、15秒、6层、50点、2枚、4次、第三段）。
var codexHighlightRe = regexp.MustCompile(`(「[^」]+」)|(\d+(?:\.\d+)?(?:%|秒|层|点|枚|次|段|米|格|个)?)`)

// codexStatLineRe 匹配纯属性命座（通常为 3 命 / 5 命）的简短加成行，例如「攻击力提高50点」「暴击伤害提高8%」。
var codexStatLineRe = regexp.MustCompile(`^(.+?)(?:提高|提升|增加|降低|减少)\s*(\d+(?:\.\d+)?(?:%|点)?)$`)

// heroDetailTabs 右侧详情面板顶部 4 段式滑动药丸分页：配装 / 定弦 / 技能 / 档案。
func (a *nativeApp) heroDetailTabs() {
	tabs := []string{"配装", "定弦", "技能", "档案"}
	trackBg := a.heroGlass(0.46)
	if a.dark {
		trackBg = s.RGBA(255, 255, 255, 0.06)
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(0, 16, 10, 16)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(3), s.Radius(10), s.Gap(2),
			s.Background(trackBg), s.BorderWidth(1), s.BorderColor(a.pal.line),
		).Children(func() {
			for i, label := range tabs {
				idx := i
				active := a.heroesState.detailTab == idx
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
						a.selectionPill("hero-detail-tab", 7, a.pal.paper, selectionPillMotion,
							s.ZIndex(0), s.Shadow(pillIndicatorShadow)).Key("pill")
					}
					ui.Text(label).Style(
						s.FontSize(11.5), s.FontWeight(weight), s.TextColor(fg),
						s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
					)
				})
				b.OnClick(func() {
					if a.heroesState.detailTab != idx {
						a.heroesState.detailTab = idx
						a.heroesState.tip = ""
						a.invalidate()
					}
				})
			}
		})
	})
}

// heroConstellationsBody 展示角色的「定弦（1~6 命）」分页：顶部 6 阶交互星轨 + 精致命座卡片列表。
func (a *nativeApp) heroConstellationsBody(r heroRow) {
	codex := data.LoadCodex()
	detail, ok := codex.Hero(r.hero.ID)

	ui.Column().Style(s.Width(s.Fill), s.Gap(11)).Children(func() {
		a.heroConstellationTrack(r, detail, ok)

		if !ok || len(detail.Constellations) == 0 {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(12, 14), s.Radius(11),
				s.Background(a.heroGlass(0.76)), s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Gap(4),
			).Children(func() {
				ui.Text("1~6 命具体效果待从游戏配表同步").Style(s.FontSize(12), s.FontWeight(s.Semibold))
				ui.Text("当前已读取你的实际命座等级；进入游戏后同步一次即可自动缓存官方 1~6 命原文。").Style(
					s.FontSize(11.5), s.TextColor(a.pal.muted), s.LineHeight(1.55),
				)
			})
			return
		}

		focus := a.heroesState.constFocus
		for _, c := range detail.Constellations {
			if focus > 0 && c.Rank != focus {
				continue
			}
			a.heroConstellationCard(c, r.owned && c.Rank <= r.grade, true)
		}

		// 聚焦单命时，底部提供「上一命 / 查看全部 / 下一命」轻量切换条
		if focus > 0 && len(detail.Constellations) > 1 {
			a.heroFocusPager(
				focus > 1,
				focus < len(detail.Constellations),
				fmt.Sprintf("← %d 命", focus-1),
				"显示全部 6 命",
				fmt.Sprintf("%d 命 →", focus+1),
				func() {
					a.heroesState.constFocus = focus - 1
					a.invalidate()
				},
				func() {
					a.heroesState.constFocus = 0
					a.invalidate()
				},
				func() {
					a.heroesState.constFocus = focus + 1
					a.invalidate()
				},
			)
		}
	})
}

// heroConstellationTrack 顶部 6 阶定弦进度星轨：一眼看清已激活命座，并支持点击节点聚焦单命。
func (a *nativeApp) heroConstellationTrack(r heroRow, detail data.HeroDetail, hasDetail bool) {
	activeLineColor := a.constAccentColor()
	idleLineColor := a.pal.line
	if a.dark {
		idleLineColor = s.RGBA(255, 255, 255, 0.14)
	}

	ui.Column().Style(
		s.Width(s.Fill), s.Padding(11, 13), s.Radius(12),
		s.Background(a.heroGlass(0.84)), s.BorderWidth(1), s.BorderColor(a.pal.line),
		s.Gap(10),
	).Children(func() {
		// 标题行
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text("定弦共鸣").Style(s.FontSize(12.5), s.FontWeight(s.Bold))
			if r.owned {
				pillBg, pillFg := a.constBadgePalette(r.grade > 0, r.grade >= 6)
				ui.Text(fmt.Sprintf("%d / 6 命", r.grade)).Style(
					s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(pillFg),
					s.Padding(1, 7), s.Radius(999), s.Background(pillBg),
				)
			} else {
				ui.Text("未拥有 · 预览").Style(
					s.FontSize(10.5), s.TextColor(a.pal.muted),
					s.Padding(1, 7), s.Radius(999), s.Background(a.pal.surface),
				)
			}
			ui.Box().Style(s.Grow(1))
			if a.heroesState.constFocus > 0 {
				allBtn := ui.ButtonBase().Style(
					s.Padding(2, 7), s.Radius(6), s.Background(a.pal.accentSoft),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text("全部").Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true))
				})
				allBtn.OnClick(func() {
					a.heroesState.constFocus = 0
					a.invalidate()
				})
			} else if hasDetail && len(detail.Constellations) > 0 {
				ui.Text("点击节点聚焦").Style(s.FontSize(10.5), s.TextColor(a.pal.muted))
			}
		})

		// 6 颗星轨节点
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			for rank := 1; rank <= 6; rank++ {
				rk := rank
				unlocked := r.owned && rk <= r.grade
				focused := a.heroesState.constFocus == rk

				nodeBg := a.pal.paper
				nodeFg := a.pal.muted
				nodeBorder := a.pal.line
				var borderW float32 = 1
				if unlocked {
					nodeBg = activeLineColor
					nodeFg = s.RGB(255, 255, 255)
					nodeBorder = activeLineColor
				}
				if focused {
					nodeBorder = a.pal.accent
					borderW = 2
					if !unlocked {
						nodeBg = a.pal.accentSoft
						nodeFg = a.pal.accent
					}
				}

				btn := ui.ButtonBase().Style(
					s.Width(30), s.Height(30), s.Radius(999), s.NoShrink(true),
					s.Background(nodeBg), s.BorderWidth(borderW), s.BorderColor(nodeBorder),
					s.Align(s.Center), s.Justify(s.Center),
				).Children(func() {
					ui.Text(fmt.Sprintf("%d", rk)).Style(
						s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(nodeFg), s.NoWrap(true),
					)
				})
				btn.OnClick(func() {
					if !hasDetail || len(detail.Constellations) == 0 {
						return
					}
					if a.heroesState.constFocus == rk {
						a.heroesState.constFocus = 0
					} else {
						a.heroesState.constFocus = rk
					}
					a.invalidate()
				})

				if rk < 6 {
					segColor := idleLineColor
					if r.owned && rk < r.grade {
						segColor = activeLineColor
					}
					ui.Box().Style(s.Grow(1), s.Height(2), s.Background(segColor), s.Radius(1), s.Margin(0, 3))
				}
			}
		})
	})
}

// heroConstellationCard 渲染单条命座卡片；glass=true 用于角色右侧毛玻璃面板，glass=false 用于抽卡弹窗。
func (a *nativeApp) heroConstellationCard(c data.HeroConstellation, unlocked bool, glass bool) {
	statLines, isStatOnly := parseStatOnlyLines(c.Desc)

	accentBar := a.pal.line
	if a.dark {
		accentBar = s.RGBA(255, 255, 255, 0.16)
	}
	cardBg := a.pal.surface
	cardBorder := a.pal.line
	badgeBg, badgeFg := a.pal.paper, a.pal.muted
	titleColor := a.pal.ink
	bodyColor := a.pal.muted

	if glass {
		cardBg = a.heroGlass(0.58)
	}
	if unlocked {
		accentBar = a.constAccentColor()
		if glass {
			cardBg = a.heroGlass(0.90)
		} else {
			cardBg = a.pal.paper
		}
		cardBorder = a.constSoftBorder()
		badgeBg, badgeFg = a.constBadgePalette(true, c.Rank == 6)
		titleColor = a.pal.ink
		bodyColor = a.pal.ink
	} else {
		titleColor = a.pal.ink
		bodyColor = a.pal.muted
	}

	ui.Row().Style(
		s.Width(s.Fill), s.Radius(11), s.Overflow(s.Clip),
		s.Background(cardBg), s.BorderWidth(1), s.BorderColor(cardBorder),
		s.Align(s.Stretch),
	).Children(func() {
		// 左侧状态竖条
		ui.Box().Style(s.Width(3.5), s.NoShrink(true), s.Background(accentBar))

		// 右侧内容主体
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(10, 12, 11, 11), s.Gap(6)).Children(func() {
			// 标题栏
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(fmt.Sprintf("%d命", c.Rank)).Style(
					s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(badgeFg),
					s.Padding(1, 6), s.Radius(6), s.Background(badgeBg), s.NoWrap(true),
				)
				ui.Text(c.Name).Style(
					s.Grow(1), s.MinWidth(0),
					s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(titleColor),
				)
				if unlocked {
					ui.Text("已激活").Style(
						s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(a.constAccentColor()),
						s.NoWrap(true),
					)
				} else if isStatOnly {
					ui.Text("属性").Style(
						s.FontSize(10), s.TextColor(a.pal.muted),
						s.Padding(1, 5), s.Radius(5), s.Background(a.pal.surface), s.NoWrap(true),
					)
				}
			})

			// 正文：纯属性命座用紧凑属性条，机制命座用带圆点的多行高亮富文本
			if isStatOnly {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for _, st := range statLines {
						rowBg := a.pal.paper
						if !glass || unlocked {
							rowBg = a.pal.surface
						}
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(5, 9), s.Radius(7),
							s.Background(rowBg), s.Align(s.Center), s.Gap(6),
						).Children(func() {
							ui.Box().Style(s.Width(4), s.Height(4), s.Radius(999), s.Background(a.constAccentColor()), s.NoShrink(true))
							ui.Text(st.label).Style(s.Grow(1), s.FontSize(11.5), s.TextColor(a.pal.muted))
							ui.Text("+"+st.value).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(a.codexNumberColor()))
						})
					}
				})
			} else {
				a.codexBulletParagraphs(c.Desc, bodyColor, 11.5)
			}
		})
	})
}

// heroSkillsBody 展示角色的「技能」分页：顶部 5 格技能选择器 + 当前技能子招式分块卡。
func (a *nativeApp) heroSkillsBody(r heroRow) {
	codex := data.LoadCodex()
	detail, ok := codex.Hero(r.hero.ID)

	if !ok || len(detail.Skills) == 0 {
		ui.Column().Style(
			s.Width(s.Fill), s.Padding(12, 14), s.Radius(11),
			s.Background(a.heroGlass(0.76)), s.BorderWidth(1), s.BorderColor(a.pal.line),
			s.Gap(4),
		).Children(func() {
			ui.Text("暂未收录该角色的技能说明").Style(s.FontSize(12), s.FontWeight(s.Semibold))
			ui.Text("待静态图鉴库更新后将自动展示完整技能与子招式解析。").Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.LineHeight(1.55))
		})
		return
	}

	idx := a.heroesState.skillTab
	if idx < 0 || idx >= len(detail.Skills) {
		idx = 0
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(11)).Children(func() {
		a.heroSkillSelectorBar(detail.Skills, idx, "hero-skill-tab", func(next int) {
			a.heroesState.skillTab = next
			a.invalidate()
		}, true)

		a.heroSkillDetailCard(detail.Skills[idx], idx+1, len(detail.Skills), true)

		if len(detail.Skills) > 1 {
			prevLabel := ""
			if idx > 0 {
				prevLabel = "← " + skillShortLabel(detail.Skills[idx-1].Index)
			}
			nextLabel := ""
			if idx < len(detail.Skills)-1 {
				nextLabel = skillShortLabel(detail.Skills[idx+1].Index) + " →"
			}
			a.heroFocusPager(
				idx > 0,
				idx < len(detail.Skills)-1,
				prevLabel,
				fmt.Sprintf("%d / %d", idx+1, len(detail.Skills)),
				nextLabel,
				func() {
					a.heroesState.skillTab = idx - 1
					a.invalidate()
				},
				nil,
				func() {
					a.heroesState.skillTab = idx + 1
					a.invalidate()
				},
			)
		}
	})
}

// heroSkillSelectorBar 顶部技能切换胶囊栏（最多 5~6 项，均分宽度 + 专属色点 + 滑动药丸）。
func (a *nativeApp) heroSkillSelectorBar(skills []data.HeroSkill, activeIdx int, pillKey string, onSelect func(int), glass bool) {
	trackBg := a.pal.surface
	if glass {
		trackBg = a.heroGlass(0.56)
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(3), s.Radius(11), s.Gap(2),
		s.Background(trackBg), s.BorderWidth(1), s.BorderColor(a.pal.line),
	).Children(func() {
		for i, sk := range skills {
			si := i
			active := si == activeIdx
			dotColor, _, _ := a.skillPalette(sk.Index)
			fg := a.pal.muted
			weight := s.Medium
			if active {
				fg = a.pal.ink
				weight = s.Bold
			}
			btn := ui.ButtonBase().Style(
				s.Grow(1), s.Basis(0), s.MinWidth(0),
				s.Height(30), s.Radius(8),
				s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				if active {
					a.selectionPill(pillKey, 8, a.pal.paper, selectionPillMotion,
						s.ZIndex(0), s.Shadow(pillIndicatorShadow)).Key("pill")
				}
				ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Position(s.Relative), s.ZIndex(1)).Children(func() {
					ui.Box().Style(s.Width(5), s.Height(5), s.Radius(999), s.Background(dotColor), s.NoShrink(true))
					ui.Text(skillShortLabel(sk.Index)).Style(
						s.FontSize(11), s.FontWeight(weight), s.TextColor(fg), s.NoWrap(true),
					)
				})
			})
			btn.OnClick(func() {
				if onSelect != nil && si != activeIdx {
					onSelect(si)
				}
			})
		}
	})
}

// heroSkillDetailCard 展示单个技能的头部抬头 + 自动解析后的【子招式】分块微卡。
func (a *nativeApp) heroSkillDetailCard(sk data.HeroSkill, order, total int, glass bool) {
	dotColor, tagBg, tagFg := a.skillPalette(sk.Index)
	sections := parseSkillSections(sk.Desc)

	headBg := a.pal.surface
	subCardBg := a.pal.surface
	if glass {
		headBg = a.heroGlass(0.88)
		subCardBg = a.heroGlass(0.76)
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
		// 技能抬头卡
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(11, 13), s.Radius(12),
			s.Background(headBg), s.BorderWidth(1), s.BorderColor(a.pal.line),
			s.Align(s.Center), s.Gap(8),
		).Children(func() {
			ui.Row().Style(
				s.Padding(2, 8), s.Radius(7), s.Background(tagBg),
				s.Align(s.Center), s.Gap(5), s.NoShrink(true),
			).Children(func() {
				ui.Box().Style(s.Width(5), s.Height(5), s.Radius(999), s.Background(dotColor), s.NoShrink(true))
				ui.Text(skillFullLabel(sk.Index)).Style(
					s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(tagFg), s.NoWrap(true),
				)
			})
			ui.Text(sk.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(14), s.FontWeight(s.Bold))
			if total > 0 {
				ui.Text(fmt.Sprintf("%d/%d", order, total)).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoWrap(true))
			}
		})

		// 子招式分块卡
		for _, sec := range sections {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(11, 13), s.Radius(11),
				s.Background(subCardBg), s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Gap(6),
			).Children(func() {
				if sec.title != "" {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Box().Style(s.Width(3), s.Height(12), s.Radius(2), s.Background(dotColor), s.NoShrink(true))
						ui.Text(sec.title).Style(
							s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink),
						)
					})
				}
				a.codexBulletParagraphs(strings.Join(sec.lines, "\n"), a.pal.ink, 11.5)
			})
		}
	})
}

// heroProfileBody 展示角色的「档案」分页：2 列信息格 + 引线寄语 + 舒展排版介绍。
func (a *nativeApp) heroProfileBody(r heroRow) {
	codex := data.LoadCodex()
	detail, ok := codex.Hero(r.hero.ID)

	ui.Column().Style(s.Width(s.Fill), s.Gap(11)).Children(func() {
		if !ok {
			ui.Text("暂无该角色的档案介绍。").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			return
		}
		// 紧凑 2 列基础信息卡
		shortMeta := []struct{ k, v string }{
			{"武器", detail.Weapon},
			{"阵营", detail.Faction},
			{"种族", detail.Race},
			{"生日", detail.Birthday},
		}
		var validShort []struct{ k, v string }
		for _, m := range shortMeta {
			if m.v != "" {
				validShort = append(validShort, m)
			}
		}
		if len(validShort) > 0 || detail.RoleTags != "" {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(10, 12), s.Radius(12),
				s.Background(a.heroGlass(0.84)), s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Gap(8),
			).Children(func() {
				for i := 0; i < len(validShort); i += 2 {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						for j := i; j < i+2 && j < len(validShort); j++ {
							m := validShort[j]
							ui.Column().Style(
								s.Grow(1), s.Basis(0), s.MinWidth(0),
								s.Padding(6, 9), s.Radius(8), s.Background(a.pal.surface), s.Gap(2),
							).Children(func() {
								ui.Text(m.k).Style(s.FontSize(10), s.TextColor(a.pal.muted))
								ui.Text(m.v).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
							})
						}
					})
				}
				if detail.RoleTags != "" {
					ui.Row().Style(
						s.Width(s.Fill), s.Padding(6, 9), s.Radius(8),
						s.Background(a.pal.surface), s.Align(s.Center), s.Gap(8),
					).Children(func() {
						ui.Text("战斗定位").Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.NoShrink(true))
						ui.Text(detail.RoleTags).Style(s.Grow(1), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
					})
				}
			})
		}

		if detail.Quote != "" {
			ui.Row().Style(
				s.Width(s.Fill), s.Radius(11), s.Overflow(s.Clip),
				s.Background(a.pal.accentSoft), s.Align(s.Stretch),
			).Children(func() {
				ui.Box().Style(s.Width(3.5), s.NoShrink(true), s.Background(a.pal.accent))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(10, 12), s.Gap(3)).Children(func() {
					ui.Text("角色寄语").Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(a.pal.accent))
					ui.Text("「"+detail.Quote+"」").Style(s.FontSize(12), s.TextColor(a.pal.ink), s.LineHeight(1.55))
				})
			})
		}

		if detail.Intro != "" {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(12, 13), s.Radius(12),
				s.Background(a.heroGlass(0.84)), s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Gap(6),
			).Children(func() {
				ui.Text("角色介绍").Style(s.FontSize(12), s.FontWeight(s.Bold))
				ui.Text(detail.Intro).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.LineHeight(1.65))
			})
		}
	})
}

// heroFocusPager 底部轻量翻页栏（用于单命聚焦或技能翻页）。
func (a *nativeApp) heroFocusPager(hasPrev, hasNext bool, prevLabel, midLabel, nextLabel string, onPrev, onMid, onNext func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Margin(2, 0, 0, 0)).Children(func() {
		if hasPrev && prevLabel != "" {
			b := ui.ButtonBase().Style(
				s.Height(26), s.Padding(0, 10), s.Radius(7),
				s.Background(a.heroGlass(0.76)), s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text(prevLabel).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(a.pal.ink), s.NoWrap(true))
			})
			b.OnClick(onPrev)
		} else {
			ui.Box().Style(s.Width(58))
		}
		ui.Box().Style(s.Grow(1))
		if onMid != nil {
			b := ui.ButtonBase().Style(
				s.Height(26), s.Padding(0, 10), s.Radius(7),
				s.Background(a.pal.accentSoft), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text(midLabel).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent), s.NoWrap(true))
			})
			b.OnClick(onMid)
		} else if midLabel != "" {
			ui.Text(midLabel).Style(s.FontSize(11), s.TextColor(a.pal.muted))
		}
		ui.Box().Style(s.Grow(1))
		if hasNext && nextLabel != "" {
			b := ui.ButtonBase().Style(
				s.Height(26), s.Padding(0, 10), s.Radius(7),
				s.Background(a.heroGlass(0.76)), s.BorderWidth(1), s.BorderColor(a.pal.line),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text(nextLabel).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(a.pal.ink), s.NoWrap(true))
			})
			b.OnClick(onNext)
		} else {
			ui.Box().Style(s.Width(58))
		}
	})
}

// codexBulletParagraphs 把多行描述拆成带柔和小圆点（多行时）与关键词/数值高亮的富文本段落。
func (a *nativeApp) codexBulletParagraphs(text string, baseColor s.Color, fontSize float32) {
	rawLines := strings.Split(strings.TrimSpace(text), "\n")
	lines := make([]string, 0, len(rawLines))
	for _, ln := range rawLines {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			lines = append(lines, ln)
		}
	}
	if len(lines) == 0 {
		return
	}
	if len(lines) == 1 {
		a.codexRichText(lines[0], baseColor, fontSize)
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		for _, ln := range lines {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(6)).Children(func() {
				ui.Box().Style(
					s.Width(4), s.Height(4), s.Radius(999), s.NoShrink(true),
					s.Background(a.pal.muted), s.Opacity(0.55), s.Margin(7, 0, 0, 0),
				)
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					a.codexRichText(ln, baseColor, fontSize)
				})
			})
		}
	})
}

// codexRichText 自动高亮文案里的「机制词」和关键数值倍率，配合舒适行高呈现。
func (a *nativeApp) codexRichText(text string, baseColor s.Color, fontSize float32) {
	a.codexRichTextColored(text, baseColor, a.pal.accent, a.codexNumberColor(), fontSize)
}

// codexRichTextColored 支持自定义专有名词与数值颜色（例如灵子技能使用游戏同款星海蓝高亮数值）。
func (a *nativeApp) codexRichTextColored(text string, baseColor, termColor, numColor s.Color, fontSize float32) {
	matches := codexHighlightRe.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		ui.Text(text).Style(s.FontSize(fontSize), s.TextColor(baseColor), s.LineHeight(1.65))
		return
	}
	ui.RichText(func() {
		pos := 0
		for _, m := range matches {
			start, end := m[0], m[1]
			if start > pos {
				ui.Text(text[pos:start])
			}
			token := text[start:end]
			if m[2] >= 0 {
				ui.Text(token).Style(s.FontWeight(s.Semibold), s.TextColor(termColor))
			} else {
				ui.Text(token).Style(s.FontWeight(s.Bold), s.TextColor(numColor))
			}
			pos = end
		}
		if pos < len(text) {
			ui.Text(text[pos:])
		}
	}).Style(s.FontSize(fontSize), s.TextColor(baseColor), s.LineHeight(1.65))
}

type codexStatLine struct {
	label string
	value string
}

// parseStatOnlyLines 判断命座文本是否全部由简短的属性提升词条组成（如 3 命 / 5 命）。
func parseStatOnlyLines(desc string) ([]codexStatLine, bool) {
	raw := strings.Split(strings.TrimSpace(desc), "\n")
	var out []codexStatLine
	for _, ln := range raw {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		// 含句号、逗号或长度偏长的一般是机制描述，不按纯属性条处理
		if len([]rune(ln)) > 20 || strings.ContainsAny(ln, "，。；：") {
			return nil, false
		}
		m := codexStatLineRe.FindStringSubmatch(ln)
		if m == nil {
			return nil, false
		}
		out = append(out, codexStatLine{label: strings.TrimSpace(m[1]), value: m[2]})
	}
	return out, len(out) > 0
}

type skillSection struct {
	title string
	lines []string
}

// parseSkillSections 把技能说明按【子招式名】拆分成独立分块，方便卡片化呈现。
func parseSkillSections(desc string) []skillSection {
	raw := strings.Split(strings.TrimSpace(desc), "\n")
	var sections []skillSection
	var cur *skillSection

	flush := func() {
		if cur != nil && (cur.title != "" || len(cur.lines) > 0) {
			sections = append(sections, *cur)
		}
		cur = nil
	}

	for _, ln := range raw {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if strings.HasPrefix(ln, "【") {
			if closeIdx := strings.Index(ln, "】"); closeIdx > len("【") {
				flush()
				title := strings.TrimSpace(ln[len("【"):closeIdx])
				rest := strings.TrimSpace(ln[closeIdx+len("】"):])
				sec := skillSection{title: title}
				if rest != "" {
					sec.lines = append(sec.lines, rest)
				}
				cur = &sec
				continue
			}
		}
		if cur == nil {
			sec := skillSection{}
			cur = &sec
		}
		cur.lines = append(cur.lines, ln)
	}
	flush()
	return sections
}

func skillShortLabel(index int) string {
	switch index {
	case 1:
		return "普攻"
	case 2:
		return "星鸣"
	case 3:
		return "星决"
	case 4:
		return "星携"
	case 5:
		return "被动"
	case 6:
		return "特性"
	default:
		return fmt.Sprintf("技%d", index)
	}
}

func skillFullLabel(index int) string {
	switch index {
	case 1:
		return "普通攻击"
	case 2:
		return "星鸣技"
	case 3:
		return "星决技"
	case 4:
		return "星携技"
	case 5:
		return "固有被动"
	case 6:
		return "特性"
	default:
		return fmt.Sprintf("技能 %d", index)
	}
}

// skillPalette 返回技能类型专属色点、徽章底色与徽章文字色。
func (a *nativeApp) skillPalette(index int) (dot, bg, fg s.Color) {
	if a.dark {
		switch index {
		case 1:
			return s.Hex("#94a3b8"), s.RGBA(148, 163, 184, 0.16), s.Hex("#cbd5e1")
		case 2:
			return s.Hex("#60a5fa"), s.RGBA(59, 130, 246, 0.18), s.Hex("#93c5fd")
		case 3:
			return s.Hex("#fb7185"), s.RGBA(244, 63, 94, 0.18), s.Hex("#fda4af")
		case 4:
			return s.Hex("#34d399"), s.RGBA(16, 185, 129, 0.18), s.Hex("#6ee7b7")
		case 5:
			return s.Hex("#a78bfa"), s.RGBA(139, 92, 246, 0.18), s.Hex("#c4b5fd")
		default:
			return s.Hex("#fbbf24"), s.RGBA(245, 158, 11, 0.18), s.Hex("#fcd34d")
		}
	}
	switch index {
	case 1:
		return s.Hex("#64748b"), s.RGBA(100, 116, 139, 0.12), s.Hex("#475569")
	case 2:
		return s.Hex("#2563eb"), s.RGBA(37, 99, 235, 0.10), s.Hex("#1d4ed8")
	case 3:
		return a.pal.accent, a.pal.accentSoft, a.pal.accent
	case 4:
		return s.Hex("#059669"), s.RGBA(5, 150, 105, 0.11), s.Hex("#047857")
	case 5:
		return s.Hex("#7c3aed"), s.RGBA(124, 58, 237, 0.11), s.Hex("#6d28d9")
	default:
		return s.Hex("#d97706"), s.RGBA(217, 119, 6, 0.12), s.Hex("#b45309")
	}
}

func (a *nativeApp) constAccentColor() s.Color {
	if a.dark {
		return s.Hex("#f59e0b")
	}
	return s.Hex("#c97a16")
}

func (a *nativeApp) constSoftBorder() s.Color {
	if a.dark {
		return s.RGBA(245, 158, 11, 0.34)
	}
	return s.RGBA(201, 122, 22, 0.30)
}

func (a *nativeApp) constBadgePalette(unlocked, full bool) (bg, fg s.Color) {
	if full {
		return a.pal.accentSoft, a.pal.accent
	}
	if unlocked {
		if a.dark {
			return s.RGBA(245, 158, 11, 0.20), s.Hex("#fbbf24")
		}
		return s.Hex("#fef3c7"), s.Hex("#b45309")
	}
	return a.pal.surface, a.pal.muted
}

func (a *nativeApp) codexNumberColor() s.Color {
	if a.dark {
		return s.Hex("#fbbf24")
	}
	return s.Hex("#b45309")
}
