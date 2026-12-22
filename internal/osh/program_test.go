package osh

import (
	"strings"
	"testing"
)

func TestTheTemplateShipsEmptyAndUnverified(t *testing.T) {
	program := Program{Sections: NewProgramTemplate()}
	if len(program.Sections) == 0 {
		t.Fatal("the outline must have sections to start from")
	}
	for _, section := range program.Sections {
		if strings.TrimSpace(section.Content) != "" {
			t.Errorf("section %q ships with text in it; the shop writes the programme, not this tool", section.Key)
		}
		if section.Sourced {
			t.Errorf("section %q ships sourced", section.Key)
		}
		if section.Mark() != "UNVERIFIED" {
			t.Errorf("section %q marks as %q", section.Key, section.Mark())
		}
		if section.Presence() != NotRecorded {
			t.Errorf("section %q presence = %s", section.Key, section.Presence())
		}
	}
	status := program.Status()
	if status.Ready {
		t.Fatal("an empty template is not ready for anything")
	}
	if !strings.Contains(status.Headline, "NOT WRITTEN") {
		t.Errorf("got %q", status.Headline)
	}
}

func TestTheBannerSaysItIsNotAPrescribedForm(t *testing.T) {
	if !strings.Contains(TemplateBanner, "THIS IS NOT A DOLE-PRESCRIBED FORM") {
		t.Error("the banner must say so in the first line")
	}
	if !strings.Contains(TemplateBanner, "NOT the list of required") {
		t.Error("the banner must say the headings are not the standard's own list")
	}
	if !strings.Contains(TemplateBanner, "Annex A for a micro") || !strings.Contains(TemplateBanner, "submitted to DOLE") {
		t.Error("the banner does not send the shop to DOLE's own template")
	}
	if !strings.Contains(TemplateBanner, "will not guess at it") {
		t.Error("the banner must say the tool does not hold that list")
	}
	if !strings.Contains(TemplateBanner, ActName) || !strings.Contains(TemplateBanner, DOName) {
		t.Error("the banner names the real instruments")
	}
}

func TestRenderedDocumentCarriesTheBannerFirst(t *testing.T) {
	program := Program{Sections: NewProgramTemplate()}
	body := program.Render(MustParseDate("2026-03-01"))

	bannerAt := strings.Index(body, "THIS IS NOT A DOLE-PRESCRIBED FORM")
	headingAt := strings.Index(body, "OCCUPATIONAL SAFETY AND HEALTH PROGRAMME")
	if bannerAt < 0 {
		t.Fatal("the rendered document must carry the banner")
	}
	if headingAt < bannerAt {
		t.Fatal("the banner goes before anything else, so a printed copy cannot be mistaken for a form")
	}
	if !strings.Contains(body, "WORKING TEMPLATE") {
		t.Error("the document's own title must say what it is")
	}
	if !strings.Contains(body, "*** NOT WRITTEN.") {
		t.Error("an empty section must be visibly empty in the document")
	}
	if !strings.Contains(body, "[the registered name of the establishment]") {
		t.Error("a detail the shop has not given must be a visible blank, not an invented value")
	}
	if !strings.Contains(body, "a prompt from this tool, not a requirement") {
		t.Error("the guidance must be labelled as this tool's prompt")
	}
}

func TestWrittenButUnsourcedSectionsRenderUnverified(t *testing.T) {
	program := Program{Sections: NewProgramTemplate()}
	section, _, _ := program.Find("policy")
	section.Content = "We will keep this workshop safe."
	if err := program.Put(section); err != nil {
		t.Fatal(err)
	}
	body := program.Render(MustParseDate("2026-03-01"))

	if !strings.Contains(body, "*** UNVERIFIED — this section has not been checked against any provision") {
		t.Error("a written but unchecked section must say so on the document")
	}
	status := program.Status()
	if status.Unverified != 1 || status.Sourced != 0 {
		t.Fatalf("status = %+v", status)
	}
	if status.Ready {
		t.Error("text in a box is not a checked section")
	}
}

func TestASectionCannotBeMarkedSourcedWithoutASourceOrContent(t *testing.T) {
	program := Program{Sections: NewProgramTemplate()}
	section, _, _ := program.Find("policy")

	section.Sourced = true
	if err := program.Put(section); err == nil {
		t.Error("an empty section cannot be marked sourced — there is nothing there to have been checked")
	}

	section.Content = "text"
	section.Source = ""
	if err := program.Put(section); err == nil {
		t.Error("sourced without saying which provision must be refused")
	}

	section.Source = "RA 11058, the copy from the DOLE regional office"
	if err := program.Put(section); err != nil {
		t.Fatalf("a written section with a source should save: %v", err)
	}
	saved, _, _ := program.Find("policy")
	if saved.Mark() != "SOURCED" {
		t.Errorf("mark = %q", saved.Mark())
	}
}

func TestTemplateIsReadyOnlyWhenEverySectionIsWrittenAndSourced(t *testing.T) {
	program := Program{Sections: NewProgramTemplate()}
	for _, section := range NewProgramTemplate() {
		section.Content = "the shop's own words for " + section.Heading
		section.Sourced = true
		section.Source = "my own copy of DO 252-25"
		if err := program.Put(section); err != nil {
			t.Fatal(err)
		}
	}
	status := program.Status()
	if !status.Ready {
		t.Fatalf("status = %+v", status)
	}
	if !strings.Contains(status.Says, "not a finding that the programme is complete") {
		t.Errorf("even a complete template must refuse to claim compliance, got %q", status.Says)
	}
	if !strings.Contains(status.Says, "only you and your own copy") {
		t.Errorf("got %q", status.Says)
	}
}

func TestNotApplicableSectionNeedsAReasonAndCountsSeparately(t *testing.T) {
	program := Program{Sections: NewProgramTemplate()}
	section, _, _ := program.Find("medical")

	section.NotApplicable = true
	if err := program.Put(section); err == nil {
		t.Error("an unexplained exclusion must be refused")
	}

	section.NAReason = "no worker in this shop is exposed to a hazard requiring surveillance; reviewed by the committee"
	if err := program.Put(section); err != nil {
		t.Fatal(err)
	}
	status := program.Status()
	if status.Tally.NotApplicable != 1 {
		t.Fatalf("tally = %+v; an exclusion has its own bucket", status.Tally)
	}
	body := program.Render(MustParseDate("2026-03-01"))
	if !strings.Contains(body, "Recorded as not applicable to this establishment") {
		t.Error("the document must show the exclusion, not a blank")
	}

	section.Content = "something"
	if err := program.Put(section); err == nil {
		t.Error("a section cannot be both written and not applicable")
	}
}

func TestAShippedSectionCannotBeDeletedOnlyExcluded(t *testing.T) {
	program := Program{Sections: NewProgramTemplate()}
	if err := program.Remove("policy"); err == nil {
		t.Fatal("deleting a shipped section would leave a hole the roll-up cannot see; it must be excluded with a reason instead")
	}
	if err := program.Remove("not-there"); err == nil {
		t.Error("removing a section that is not there must be reported")
	}

	custom := Section{Key: "fire-drill-log", Heading: "Fire drill log", Content: "quarterly"}
	if err := program.Put(custom); err != nil {
		t.Fatal(err)
	}
	saved, _, _ := program.Find("fire-drill-log")
	if !saved.Custom {
		t.Error("a section the operator added is marked as theirs")
	}
	if err := program.Remove("fire-drill-log"); err != nil {
		t.Errorf("their own section is theirs to remove: %v", err)
	}
}

func TestNormaliseProgramAddsBackAMissingShippedSection(t *testing.T) {
	program := Program{Sections: []Section{
		{Key: "policy", Heading: "Policy", Content: "ours", Sourced: true, Source: "my copy"},
		{Key: "mine", Heading: "Mine", Content: "x"},
	}}
	NormaliseProgram(&program)

	if _, _, ok := program.Find("emergency"); !ok {
		t.Fatal("a shipped section the file does not carry must come back, empty")
	}
	policy, _, _ := program.Find("policy")
	if !policy.Sourced || policy.Content != "ours" {
		t.Error("the operator's own work must survive")
	}
	if policy.Guidance == "" {
		t.Error("the guidance comes from the build so a wording fix reaches an existing file")
	}
	mine, _, _ := program.Find("mine")
	if !mine.Custom {
		t.Error("a section the build does not ship is the operator's")
	}
	// Shipped sections come first, in the build's order.
	if program.Sections[0].Key != "policy" {
		t.Errorf("first section = %q", program.Sections[0].Key)
	}
	if program.Sections[len(program.Sections)-1].Key != "mine" {
		t.Errorf("the operator's own sections come after the outline, got %q last", program.Sections[len(program.Sections)-1].Key)
	}
}

func TestNormaliseProgramUnsourcesASectionEmptiedByHand(t *testing.T) {
	program := Program{Sections: []Section{{Key: "policy", Heading: "Policy", Sourced: true, Source: "my copy"}}}
	NormaliseProgram(&program)
	policy, _, _ := program.Find("policy")
	if policy.Sourced {
		t.Error("an empty section claiming to be sourced must not be believed")
	}
}

func TestNormaliseProgramDropsAnUnknownRiskClass(t *testing.T) {
	program := Program{RiskClass: "extremely dangerous"}
	NormaliseProgram(&program)
	if program.RiskClass != "" {
		t.Errorf("RiskClass = %q; a class outside the standard's three must not survive", program.RiskClass)
	}
}
