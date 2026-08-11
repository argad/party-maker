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

type xQuestion struct {
	Price   int      `xml:"price,attr"`
	Type    *xType   `xml:"type"`
	Atoms   []xAtom  `xml:"scenario>atom"`
	Answers []string `xml:"right>answer"`
}

// xType — <type name="auction"/> или <type name="bagcat"><param .../></type>.
// Параметры в MVP не читаются: такие вопросы играются как обычные.
type xType struct {
	Name string `xml:"name,attr"`
}

type xAtom struct {
	Type string `xml:"type,attr"`
	Text string `xml:",chardata"`
}
