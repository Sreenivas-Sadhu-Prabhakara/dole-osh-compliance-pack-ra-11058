package osh

import (
	"fmt"
	"sort"
	"strings"
)

// THE OSH PROGRAM TEMPLATE LIVES IN THIS FILE AND NOWHERE ELSE.
//
// This tool does NOT generate a company OSH programme. It will not, and the
// reason matters more than the feature.
//
// RA 11058 and DO 252-25 require a written OSH programme and they specify what
// it has to contain. This tool does not hold that list. A document produced
// from a list this tool made up would look finished — headings, sections, the
// shop's name at the top — and would be missing whatever the standard requires
// that the tool never thought of. An operator would file it, an inspector
// would read it, and the gap would be found at the worst possible moment: a
// shop convinced it had a programme, workers covered by a document that left
// out the thing that would have protected them.
//
// So what this file holds is a STRUCTURED TEMPLATE THE SHOP COMPLETES. It is
// this tool's own working outline. Every section is marked sourced or
// unverified. "Unverified" is the shipped state of every section in it,
// including the headings: the headings themselves are a reasonable outline for
// a safety programme and are NOT taken from the standard's own list of required
// contents, because this tool does not hold that list.
//
// The document the tool writes out says all of that on its face, at the top,
// before anything else. The operator adds the sections their own copy of the
// standard requires and marks each one sourced as they check it off.

// TemplateBanner is printed at the head of every rendered document and shown in
// the interface above the editor. It is deliberately blunt.
const TemplateBanner = "THIS IS NOT A DOLE-PRESCRIBED FORM.\n" +
	"This is a working template belonging to this tool. The section headings below are this\n" +
	"tool's own outline for a safety and health programme. They are NOT the list of required\n" +
	"contents from " + ActName + "\n" +
	"or " + DOName + ", because this tool does not hold\n" +
	"that list and will not guess at it.\n" +
	"\n" +
	"Before you rely on this document, at an inspection or anywhere else: open your own copy of\n" +
	"RA 11058 and DO 252-25, read what the programme is required to contain, add every section\n" +
	"this outline is missing, and mark each section SOURCED against the provision you read it in.\n" +
	"A section still marked UNVERIFIED has been checked against nothing.\n" +
	"\n" +
	"DO 252-25 has programme templates of its own: Annex A for a micro establishment, Annex B\n" +
	"for a small, medium or large one. Your programme has to follow that template and be\n" +
	"submitted to DOLE, with a copy kept at the workplace. Use this document to prepare it."

// Section is one part of the template.
type Section struct {
	Key     string `json:"key"`
	Heading string `json:"heading"`
	// Guidance is what this tool suggests the section covers. It is a prompt,
	// not a requirement, and the document says so.
	Guidance string `json:"guidance"`
	// Content is the shop's own text. Empty means NOT WRITTEN, which is what
	// the roll-up counts it as.
	Content string `json:"content"`
	// Sourced records that the operator has checked this section against a
	// provision of the standard and written down which one. Until then the
	// section renders UNVERIFIED.
	Sourced bool   `json:"sourced"`
	Source  string `json:"source"`
	// NotApplicable, with a reason, records a deliberate decision that the
	// section does not apply to this shop.
	NotApplicable bool   `json:"notApplicable"`
	NAReason      string `json:"naReason"`
	// Custom marks a section the operator added, as against one this tool
	// shipped. A custom section carries no suggestion from this tool at all.
	Custom bool `json:"custom"`
	// Order is the department order the section was checked against; see
	// orders.go.
	Order Order `json:"order,omitempty"`
}

// WrongOrder reports a section checked against the replaced order only.
func (s Section) WrongOrder() bool { return s.Sourced && !s.NotApplicable && s.Order != OrderCurrent }

// Presence is the three-way state of this section.
func (s Section) Presence() Presence {
	switch {
	case s.NotApplicable:
		return NotApplicable
	case strings.TrimSpace(s.Content) == "":
		return NotRecorded
	default:
		return Recorded
	}
}

// Mark is the word the document and the interface print beside the heading.
func (s Section) Mark() string {
	switch {
	case s.NotApplicable:
		return "NOT APPLICABLE"
	case s.WrongOrder():
		return "CHECK AGAIN"
	case s.Sourced:
		return "SOURCED"
	default:
		return "UNVERIFIED"
	}
}

// Validate checks a section before it is saved.
func (s *Section) Validate() error {
	s.Key = clip(s.Key, 64)
	s.Heading = clip(s.Heading, 200)
	s.Guidance = clip(s.Guidance, MaxTextLen)
	s.Content = clip(s.Content, 20000)
	s.Source = clip(s.Source, MaxTextLen)
	s.NAReason = clip(s.NAReason, MaxTextLen)
	switch {
	case s.Key == "":
		return fmt.Errorf("a section needs a key")
	case s.Heading == "":
		return fmt.Errorf("section %s needs a heading", s.Key)
	case s.Sourced && strings.TrimSpace(s.Content) == "":
		return fmt.Errorf("section %q cannot be marked sourced while it is empty — there is nothing there to have been checked", s.Heading)
	case s.Sourced && strings.TrimSpace(s.Source) == "":
		return fmt.Errorf("section %q cannot be marked sourced without saying which provision you read it in", s.Heading)
	case s.NotApplicable && strings.TrimSpace(s.NAReason) == "":
		return fmt.Errorf("section %q cannot be recorded as not applicable without a reason", s.Heading)
	case s.NotApplicable && strings.TrimSpace(s.Content) != "":
		return fmt.Errorf("section %q cannot be both written and not applicable", s.Heading)
	}
	return nil
}

// NewProgramTemplate is the outline this tool ships: a plausible set of
// headings for a small manufacturing or fabrication shop, every one of them
// unverified, every one of them empty.
//
// Nothing in this list is claimed to be a required content of an OSH programme
// under RA 11058 or DO 252-25. It is a starting outline for an operator who
// would otherwise face a blank page.
func NewProgramTemplate() []Section {
	outline := []struct{ key, heading, guidance string }{
		{"policy", "Safety and health policy",
			"The shop's own statement of its commitment, signed and dated by the owner or the most senior person on site."},
		{"organisation", "Who holds which safety role",
			"Name the safety officer or officers, the first-aiders, and every member of the OSH committee, with the training each of them holds. The Workers and Requirements screens hold these; this section is where the shop writes down who they are and what each is responsible for."},
		{"committee", "The OSH committee and how workers are consulted",
			"How the committee is composed, how often it meets, how a worker raises a hazard, and what happens to a concern once raised."},
		{"hazards", "Hazard identification and risk assessment",
			"How hazards are found, how often the assessment is reviewed, who does it, and what happens to the result. The Hazard register holds the assessment itself."},
		{"controls", "Control measures and personal protective equipment",
			"What is in place for each significant hazard, in the order the shop applies them, and what PPE is issued, to whom, and how it is maintained and replaced."},
		{"training", "Training, orientation and competence",
			"Which training each role holds, who provides it, when it is refreshed, and the orientation a new worker gets before they start on the floor."},
		{"medical", "Health surveillance and medical services",
			"The medical examinations workers undergo, how often, who carries them out, and where the records are kept and by whom."},
		{"emergency", "Emergency preparedness and response",
			"Fire, electrical, chemical spill, machine entrapment and whatever else this shop can actually face. Who does what, where people go, who calls whom, and when it was last practised."},
		{"accidents", "Reporting and investigating accidents and illnesses",
			"How an accident or illness is reported inside the shop, who investigates, what the report has to contain, and what is filed outside and by when. The Accident register holds the records."},
		{"records", "Records and reports",
			"Which records are kept, where, for how long, who may read them, and which reports go out and when."},
		{"review", "Reviewing the programme",
			"How often this document is reviewed, by whom, and what triggers a review out of turn — an accident, a new process, a change in the standards."},
	}
	sections := make([]Section, 0, len(outline))
	for _, row := range outline {
		sections = append(sections, Section{Key: row.key, Heading: row.heading, Guidance: row.guidance})
	}
	return sections
}

// Program is the template with the shop's own details.
type Program struct {
	// Establishment is the shop's own name and address, and the person
	// answerable for the programme.
	Establishment string    `json:"establishment"`
	Address       string    `json:"address"`
	Responsible   string    `json:"responsible"`
	RiskClass     string    `json:"riskClass"`
	RiskSource    string    `json:"riskSource"`
	ReviewedOn    Date      `json:"reviewedOn"`
	Sections      []Section `json:"sections"`
	// riskWrongOrder is set by Register.Normalise, like the four fields above.
	riskWrongOrder bool
}

// MaxSections caps the template.
const MaxSections = 100

// Find returns a section by key.
func (p Program) Find(key string) (Section, int, bool) {
	for i, section := range p.Sections {
		if section.Key == key {
			return section, i, true
		}
	}
	return Section{}, -1, false
}

// Put saves one section, adding it where the key is new.
func (p *Program) Put(section Section) error {
	if err := section.Validate(); err != nil {
		return err
	}
	if _, index, ok := p.Find(section.Key); ok {
		// A shipped section keeps its Custom flag and its guidance; the
		// operator edits the content, the heading and the marks.
		section.Order = ""
		if section.Sourced {
			section.Order = orderSaved(section.Source, p.Sections[index].Source, p.Sections[index].Order)
		}
		section.Custom = p.Sections[index].Custom
		if !section.Custom && strings.TrimSpace(section.Guidance) == "" {
			section.Guidance = p.Sections[index].Guidance
		}
		p.Sections[index] = section
		return nil
	}
	if len(p.Sections) >= MaxSections {
		return fmt.Errorf("the template holds %d sections, which is this tool's limit", MaxSections)
	}
	section.Custom = true
	section.Order = ""
	if section.Sourced {
		section.Order = orderSaved(section.Source, "", "")
	}
	p.Sections = append(p.Sections, section)
	return nil
}

// Remove drops a section the operator added. A section this tool shipped
// cannot be removed — it is recorded as not applicable instead, with a reason,
// so the roll-up can tell a deliberate exclusion from a quiet deletion.
func (p *Program) Remove(key string) error {
	section, index, ok := p.Find(key)
	if !ok {
		return fmt.Errorf("no section %q in the template", key)
	}
	if !section.Custom {
		return fmt.Errorf("section %q came with this tool's outline and is not deleted; record it as not applicable with a reason instead, so the roll-up shows an exclusion rather than a hole", section.Heading)
	}
	p.Sections = append(p.Sections[:index], p.Sections[index+1:]...)
	return nil
}

// ProgramStatus is the roll-up of the template, with "not written" its own
// visible bucket and the unverified count always on the face of it.
type ProgramStatus struct {
	Tally Tally `json:"tally"`
	// Unverified counts written sections nobody has checked against the
	// standard, or that were checked only against the order it replaced.
	Unverified int `json:"unverified"`
	// Sourced counts written sections checked against a named provision.
	Sourced  int    `json:"sourced"`
	Headline string `json:"headline"`
	Says     string `json:"says"`
	// Ready is false whenever anything is unwritten or unverified. It never
	// becomes true just because every section has text in it.
	Ready bool `json:"ready"`
}

// Status rolls the template up.
func (p Program) Status() ProgramStatus {
	status := ProgramStatus{}
	for _, section := range p.Sections {
		status.Tally.Count(section.Presence())
		if section.Presence() != Recorded {
			continue
		}
		if section.Sourced && !section.WrongOrder() {
			status.Sourced++
		} else {
			status.Unverified++
		}
	}
	status.Says = status.Tally.Says("sections")
	switch {
	case status.Tally.NotRecorded > 0:
		status.Headline = fmt.Sprintf("%d section(s) NOT WRITTEN", status.Tally.NotRecorded)
	case status.Unverified > 0:
		status.Headline = fmt.Sprintf("Every section written, %d still UNVERIFIED against the standard", status.Unverified)
	case status.Tally.Total() == 0:
		status.Headline = "The template is empty"
	default:
		status.Headline = fmt.Sprintf("%d section(s) written and marked sourced", status.Sourced)
		status.Ready = true
	}
	if status.Ready {
		status.Says += " Every section carries a provision you recorded against it. That is this tool's whole test, and it is not a finding that the programme is complete or that it satisfies the standard — only you and your own copy of RA 11058 and DO 252-25 can say that."
	} else {
		status.Says += fmt.Sprintf(" %d written section(s) have not been checked against the rules in force. A section marked UNVERIFIED is this tool's own suggestion and no more.", status.Unverified)
	}
	return status
}

// Render writes the template out as plain text, banner first.
//
// This is the ONE place the document's layout is decided. There is no second
// renderer, no PDF, no "official" variant, and the words at the top are not
// optional: they go out with every copy, so a document that leaves this tool
// cannot be mistaken for a prescribed form on its way to an inspection.
func (p Program) Render(asOf Date) string {
	var out strings.Builder
	line := func(text string) { out.WriteString(text); out.WriteByte('\n') }
	rule := func() { line(strings.Repeat("=", 84)) }

	rule()
	line(TemplateBanner)
	rule()
	out.WriteByte('\n')

	line("OCCUPATIONAL SAFETY AND HEALTH PROGRAMME — WORKING TEMPLATE")
	line(strings.Repeat("-", 84))
	line("Establishment:        " + blank(p.Establishment, "the registered name of the establishment"))
	line("Address:              " + blank(p.Address, "the address of the workplace this programme covers"))
	line("Person answerable:    " + blank(p.Responsible, "the name and position of the person answerable for this programme"))
	line("Risk classification:  " + blank(p.RiskClass, "low, medium or high, as you classified it from your own copy of the standard"))
	line("  classified from:    " + blank(p.RiskSource, "where you read the classification — this tool does not classify you"))
	if p.riskWrongOrder {
		line("  *** " + strings.ToUpper(wrongOrderSays(OrderFormer)) + ". ***")
	}
	line("Programme reviewed:   " + blank(p.ReviewedOn.Long(), "the date this programme was last reviewed"))
	line("Template rendered:    " + asOf.Long() + " by the DOLE OSH Compliance Pack, an Open MSME tool")
	out.WriteByte('\n')

	status := p.Status()
	line("STATE OF THIS TEMPLATE")
	line(strings.Repeat("-", 84))
	line("  " + status.Headline)
	line("  sections written: " + fmt.Sprint(status.Tally.Recorded) +
		"   not written: " + fmt.Sprint(status.Tally.NotRecorded) +
		"   recorded as not applicable: " + fmt.Sprint(status.Tally.NotApplicable))
	line("  of those written — sourced against a provision: " + fmt.Sprint(status.Sourced) +
		"   UNVERIFIED: " + fmt.Sprint(status.Unverified))
	out.WriteByte('\n')

	for i, section := range p.Sections {
		line(fmt.Sprintf("%d. %s   [%s]", i+1, strings.ToUpper(section.Heading), section.Mark()))
		line(strings.Repeat("-", 84))
		switch {
		case section.NotApplicable:
			line("  Recorded as not applicable to this establishment.")
			line("  Reason: " + section.NAReason)
		case strings.TrimSpace(section.Content) == "":
			line("  *** NOT WRITTEN. This section is empty. ***")
			if strings.TrimSpace(section.Guidance) != "" {
				line("  What this tool suggests it covers (a prompt from this tool, not a requirement")
				line("  from the standard): " + section.Guidance)
			}
		default:
			for _, paragraph := range strings.Split(section.Content, "\n") {
				line("  " + paragraph)
			}
			if section.Sourced {
				line("")
				line("  Checked against: " + section.Source)
				if section.WrongOrder() {
					line("  *** " + strings.ToUpper(wrongOrderSays(section.Order)) + ". ***")
				}
			} else {
				line("")
				line("  *** UNVERIFIED — this section has not been checked against any provision of")
				line("      RA 11058 or DO 252-25. ***")
			}
		}
		out.WriteByte('\n')
	}

	line("CONSTRUCTION OR INSTALLATION WORK")
	line(strings.Repeat("-", 84))
	line("  " + CSHPNote)
	out.WriteByte('\n')

	rule()
	line("END OF TEMPLATE. Signed copies, the hazard register, training certificates, committee")
	line("minutes and accident reports are separate records and are not reproduced here.")
	rule()
	return out.String()
}

func blank(value, what string) string {
	if strings.TrimSpace(value) == "" {
		return "[" + what + "]"
	}
	return strings.TrimSpace(value)
}

// NormaliseProgram repairs a program loaded from a data file: any section this
// build ships that the file does not carry is added back, empty and unverified,
// and the shipped sections keep their order ahead of the operator's own.
func NormaliseProgram(p *Program) {
	p.Establishment = clip(p.Establishment, 200)
	p.Address = clip(p.Address, MaxTextLen)
	p.Responsible = clip(p.Responsible, 200)
	p.RiskClass = strings.ToLower(clip(p.RiskClass, 32))
	p.RiskSource = clip(p.RiskSource, MaxTextLen)
	if p.RiskClass != "" && !containsFold(RiskClasses, p.RiskClass) {
		p.RiskClass = ""
	}

	shipped := NewProgramTemplate()
	order := map[string]int{}
	for i, section := range shipped {
		order[section.Key] = i
	}
	have := map[string]bool{}
	for _, section := range p.Sections {
		have[section.Key] = true
	}
	for _, section := range shipped {
		if !have[section.Key] {
			p.Sections = append(p.Sections, section)
		}
	}
	for i := range p.Sections {
		if index, ok := order[p.Sections[i].Key]; ok {
			p.Sections[i].Custom = false
			// Guidance is this tool's and is refreshed from the build, so a
			// wording fix reaches an existing data file.
			p.Sections[i].Guidance = shipped[index].Guidance
		} else {
			p.Sections[i].Custom = true
		}
		if strings.TrimSpace(p.Sections[i].Content) == "" {
			p.Sections[i].Sourced = false
		}
		if !p.Sections[i].Sourced {
			p.Sections[i].Order = ""
		} else if p.Sections[i].Order == "" {
			p.Sections[i].Order = orderOf(p.Sections[i].Source, OrderFormer)
		}
	}
	sort.SliceStable(p.Sections, func(i, j int) bool {
		a, aOK := order[p.Sections[i].Key]
		b, bOK := order[p.Sections[j].Key]
		switch {
		case aOK && bOK:
			return a < b
		case aOK:
			return true
		case bOK:
			return false
		default:
			return false
		}
	})
}
