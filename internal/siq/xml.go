package siq

// Отображение content.xml на структуры. Имена без пространства имён —
// encoding/xml сопоставляет по локальному имени, а пак объявляет
// xmlns="http://vladimirkhil.com/ygpackage3.0.xsd".

type xPackage struct {
	Name   string   `xml:"name,attr"`
	Rounds []xRound `xml:"rounds>round"`
}

type xRound struct {
	Name   string   `xml:"name,attr"`
	Type   string   `xml:"type,attr"`
	Themes []xTheme `xml:"themes>theme"`
}

type xTheme struct {
	Name      string      `xml:"name,attr"`
	Comment   string      `xml:"info>comments"`
	Questions []xQuestion `xml:"questions>question"`
}

// xQuestion описывает вопрос сразу в двух версиях формата.
//
// В версии 4 содержимое лежит в <scenario> атомами, в версии 5 — в <params>
// с явным делением на вопрос и ответ. Какая перед нами, определяется наличием
// <params>, а не атрибутом version: так надёжнее.
type xQuestion struct {
	Price int `xml:"price,attr"`

	// v4: <question><type name="auction"/></question>
	Type *xType `xml:"type"`
	// v5: <question type="secret">
	TypeAttr string  `xml:"type,attr"`
	Atoms    []xAtom `xml:"scenario>atom"`

	// v5: <params><param name="question" type="content">…</param></params>
	Params []xParam `xml:"params>param"`

	Answers []string `xml:"right>answer"`
}

// xType — v4: <type name="auction"/> или <type name="bagcat"><param .../></type>.
// Параметры в MVP не читаются: такие вопросы играются как обычные.
type xType struct {
	Name string `xml:"name,attr"`
}

type xAtom struct {
	Type string `xml:"type,attr"`
	Text string `xml:",chardata"`
}

// xParam — узел версии 5. Бывает трёх видов: контент (внутри <item>),
// группа вложенных параметров (варианты ответа) и простое значение текстом.
type xParam struct {
	Name  string   `xml:"name,attr"`
	Type  string   `xml:"type,attr"`
	Items []xItem  `xml:"item"`
	Group []xParam `xml:"param"`
	Value string   `xml:",chardata"`
}

// xItem — единица контента версии 5. isRef="True" означает, что внутри имя
// файла из архива, иначе это текст (или ссылка, которую мы не поддерживаем).
type xItem struct {
	Type  string `xml:"type,attr"`
	IsRef string `xml:"isRef,attr"`
	Text  string `xml:",chardata"`
}
