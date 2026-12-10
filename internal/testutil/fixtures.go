package testutil

import "strings"

const constitution = `---
law_id: "321CONSTITUTION"
law_num: "昭和二十一年憲法"
title: "日本国憲法"
title_kana: "にほんこくけんぽう"
abbrev: null
law_type: "Constitution"
category: "憲法"
revision_id: "321CONSTITUTION_19470503_000000000000000"
source: "https://laws.e-gov.go.jp/law/321CONSTITUTION"
---

# 日本国憲法

## 第一章　天皇

### 第一条

天皇は、日本国の象徴であり日本国民統合の象徴であつて、この地位は、主権の存する日本国民の総意に基く。
`

const penalCode = `---
law_id: "140AC0000000045"
law_num: "明治四十年法律第四十五号"
title: "刑法"
title_kana: "けいほう"
abbrev: null
law_type: "Act"
category: "刑事"
revision_id: "140AC0000000045_19470503_000000000000000"
source: "https://laws.e-gov.go.jp/law/140AC0000000045"
---

# 刑法

## 第二編　罪

### 第二十六章　殺人の罪

#### 第百九十九条（殺人）

人を殺した者は、死刑又は無期若しくは五年以上の拘禁刑に処する。
`

const privacyOrder = `---
law_id: "415CO0000000507"
law_num: "平成十五年政令第五百七号"
title: "個人情報の保護に関する法律施行令"
title_kana: "こじんじょうほうのほごにかんするほうりつしこうれい"
abbrev: null
law_type: "CabinetOrder"
category: "憲法"
revision_id: "415CO0000000507_20170530_000000000000000"
source: "https://laws.e-gov.go.jp/law/415CO0000000507"
---

# 個人情報の保護に関する法律施行令

### 第一条（定義）

政令本文。
`

const repealed = `---
law_id: "411AC0000000087"
law_num: "平成十一年法律第八十七号"
title: "廃止される法律"
title_kana: "はいしされるほうりつ"
abbrev: "廃止法,廃止予定法"
law_type: "Act"
category: "行政組織"
revision_id: "411AC0000000087_20170530_000000000000000"
source: "https://laws.e-gov.go.jp/law/411AC0000000087"
---

# 廃止される法律

### 第一条

廃止前の本文。
`

// privacy returns version 1..3 of a small 個人情報保護法 with
// variable heading depths, 附則 and a range-deletion heading.
func privacy(v int) string {
	rev := map[int]string{1: "20170530_427AC0000000065", 2: "20201212_502AC0000000044", 3: "20270401_506AC0000000005"}[v]
	art16 := "この法律において「個人情報」とは、生存する個人に関する情報をいう。"
	if v >= 2 {
		art16 = "この法律において「個人情報」とは、生存する個人に関する情報であって、次の各号のいずれかに該当するものをいう。\n\n- 一 氏名\n- 二 個人識別符号\n\n２　この法律において「個人識別符号」とは、符号をいう。"
	}
	if v >= 3 {
		art16 = strings.Replace(art16, "符号をいう", "政令で定める符号をいう", 1)
	}
	b := `---
law_id: "415AC0000000057"
law_num: "平成十五年法律第五十七号"
title: "個人情報の保護に関する法律"
title_kana: "こじんじょうほうのほごにかんするほうりつ"
abbrev: "個人情報保護法"
law_type: "Act"
category: "憲法"
revision_id: "415AC0000000057_` + rev + `"
source: "https://laws.e-gov.go.jp/law/415AC0000000057"
---

# 個人情報の保護に関する法律

## 第一章　総則

### 第一条（目的）

この法律は、個人の権利利益を保護することを目的とする。

## 第二章　定義

### 第一節　通則

#### 第十六条（定義）

` + art16 + "\n"
	if v >= 2 {
		b += "\n#### 第十六条の二（基本指針）\n\n国は、基本指針を定める。\n"
	}
	b += `
##### 第十七条（利用目的）

利用目的を特定しなければならない。

#### 第十八条から第二十条まで

削除

## 附　則

### 第一条（施行期日）

この法律は、公布の日から施行する。

## 附　則（令和二年六月一二日法律第四四号　抄）

### 第一条（施行期日）

この法律は、公布の日から起算して二年を超えない範囲内において政令で定める日から施行する。

## 別表第一（第二条関係）

<table><tr><td>表</td></tr></table>
`
	return b
}
