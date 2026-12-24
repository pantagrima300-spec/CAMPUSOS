package catalog

import (
	"net/http"
	"strings"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

// The taxonomy is a curated, static list of common degree programmes and fields of study (using the names
// in common use in Indian higher education, with the usual international equivalents). It is a convenience
// for filling in a workspace, not an official register and not exhaustive: every picker also accepts a
// student's own wording ("Other"). Nothing here implies that any university offers a given programme.

type TaxProgramme struct {
	Name  string `json:"name"`
	Group string `json:"group"` // key into Groups; "" means no suggested list, ask the student
}

type TaxLevel struct {
	Key        string         `json:"key"`
	Label      string         `json:"label"`
	Programmes []TaxProgramme `json:"programmes"`
}

type Taxonomy struct {
	Levels    []TaxLevel          `json:"levels"`
	Groups    map[string][]string `json:"groups"`
	Statement string              `json:"statement"`
}

const taxonomyStatement = "These lists are common programme and branch names, not an official register, and do not mean any particular university offers them. If yours is missing, choose Other and type it."

var engineering = []string{
	"Computer Science & Engineering", "CSE (Artificial Intelligence & Machine Learning)", "CSE (Data Science)", "CSE (Cyber Security)", "CSE (Internet of Things)",
	"CSE (Cloud Computing)", "CSE (Blockchain Technology)", "CSE (Software Engineering)", "Information Technology", "Computer Engineering",
	"Artificial Intelligence & Data Science", "Artificial Intelligence & Machine Learning", "Data Science", "Software Engineering",
	"Electronics & Communication Engineering", "Electrical & Electronics Engineering", "Electrical Engineering", "Electronics & Instrumentation Engineering",
	"Electronics & Computer Engineering", "Electronics & Telecommunication Engineering", "VLSI Design", "Embedded Systems", "Power Systems",
	"Mechanical Engineering", "Mechatronics", "Robotics & Automation", "Automobile Engineering", "Aerospace Engineering", "Aeronautical Engineering",
	"Civil Engineering", "Structural Engineering", "Environmental Engineering", "Chemical Engineering", "Polymer Engineering", "Petroleum Engineering",
	"Mining Engineering", "Metallurgical & Materials Engineering", "Ceramic Engineering", "Industrial & Production Engineering", "Industrial Engineering & Management",
	"Biotechnology", "Biomedical Engineering", "Bioinformatics", "Agricultural Engineering", "Food Technology", "Textile Engineering", "Marine Engineering",
	"Naval Architecture", "Instrumentation & Control Engineering", "Nanotechnology", "Fire & Safety Engineering", "Geoinformatics", "Printing Technology", "Dairy Technology",
}

var sciences = []string{
	"Physics", "Chemistry", "Mathematics", "Statistics", "Computer Science", "Information Technology", "Data Science", "Electronics", "Biotechnology",
	"Microbiology", "Biochemistry", "Botany", "Zoology", "Life Sciences", "Biology", "Genetics", "Bioinformatics", "Environmental Science", "Geology",
	"Geography", "Forensic Science", "Agriculture", "Horticulture", "Home Science", "Food Science & Nutrition", "Nutrition & Dietetics", "Psychology",
	"Applied Mathematics", "Applied Physics", "Industrial Chemistry", "Materials Science", "Anthropology", "Fashion & Textile Science",
}

var business = []string{
	"General", "Finance", "Marketing", "Human Resource Management", "Operations Management", "Business Analytics", "International Business", "Entrepreneurship",
	"Digital Marketing", "Banking & Insurance", "Accounting & Taxation", "Supply Chain & Logistics", "Retail Management", "Agribusiness", "Healthcare & Hospital Management",
	"Information Systems", "Sports Management", "Event Management", "Hospitality & Tourism", "Aviation Management",
}

var arts = []string{
	"English", "Hindi", "Sanskrit", "Urdu", "Punjabi", "Bengali", "Tamil", "Telugu", "Marathi", "Foreign Languages", "Linguistics", "History", "Political Science",
	"Economics", "Sociology", "Psychology", "Philosophy", "Geography", "Public Administration", "International Relations", "Journalism & Mass Communication",
	"Education", "Fine Arts", "Music", "Dance", "Theatre", "Social Work", "Library & Information Science", "Anthropology", "Archaeology", "Religious Studies", "Rural Development",
}

var computing = []string{
	"General", "Data Science", "Artificial Intelligence & Machine Learning", "Cyber Security", "Cloud Computing", "Full Stack Development", "Mobile Application Development",
	"Game Development", "Software Engineering", "Data Analytics", "Blockchain", "Internet of Things",
}

var law = []string{
	"Corporate Law", "Criminal Law", "Constitutional Law", "Intellectual Property Law", "International Law", "Taxation Law", "Cyber Law", "Environmental Law",
	"Human Rights Law", "Family Law", "Labour Law", "Business Law", "General",
}

var medicine = []string{
	"General Medicine", "General Surgery", "Paediatrics", "Obstetrics & Gynaecology", "Orthopaedics", "Anaesthesiology", "Radiology", "Dermatology", "Psychiatry",
	"ENT", "Ophthalmology", "Pathology", "Microbiology", "Pharmacology", "Physiology", "Anatomy", "Biochemistry", "Community Medicine", "Emergency Medicine",
	"Forensic Medicine", "Dentistry", "Physiotherapy", "Nursing", "Public Health", "General",
}

var pharmacy = []string{"Pharmaceutics", "Pharmacology", "Pharmaceutical Chemistry", "Pharmacognosy", "Pharmacy Practice", "Quality Assurance", "Regulatory Affairs", "Industrial Pharmacy", "General"}

var design = []string{
	"Architecture", "Interior Design", "Fashion Design", "Product Design", "Communication Design", "UX / Interaction Design", "Graphic Design", "Animation & VFX",
	"Industrial Design", "Textile Design", "Urban Planning", "Landscape Architecture", "Film & Video", "Photography", "General",
}

var education = []string{"General", "Science", "Mathematics", "Social Science", "English", "Hindi", "Languages", "Commerce", "Physical Education", "Special Education", "Computer Science", "Early Childhood Education"}

func p(name, group string) TaxProgramme { return TaxProgramme{Name: name, Group: group} }

var taxonomy = Taxonomy{
	Statement: taxonomyStatement,
	Groups: map[string][]string{
		"engineering": engineering, "science": sciences, "business": business, "arts": arts, "computing": computing,
		"law": law, "medicine": medicine, "pharmacy": pharmacy, "design": design, "education": education,
	},
	Levels: []TaxLevel{
		{Key: "school", Label: "Diploma / certificate", Programmes: []TaxProgramme{
			p("Diploma (Engineering / Polytechnic)", "engineering"), p("Advanced Diploma", ""), p("Certificate course", ""), p("ITI trade", ""),
		}},
		{Key: "undergraduate", Label: "Undergraduate", Programmes: []TaxProgramme{
			p("B.Tech", "engineering"), p("B.E.", "engineering"), p("B.Sc", "science"), p("B.Sc (Hons)", "science"), p("BCA", "computing"),
			p("B.Com", "business"), p("B.Com (Hons)", "business"), p("BBA", "business"), p("BA", "arts"), p("BA (Hons)", "arts"),
			p("B.Arch", "design"), p("B.Des", "design"), p("BFA", "design"), p("B.Pharm", "pharmacy"), p("B.Ed", "education"),
			p("BHM (Hotel Management)", "business"), p("BJMC (Journalism & Mass Communication)", "arts"), p("B.Voc", ""), p("B.Planning", "design"),
			p("LLB (3 year)", "law"), p("BA LLB (5 year)", "law"), p("BBA LLB (5 year)", "law"), p("B.Com LLB (5 year)", "law"), p("B.Sc LLB (5 year)", "law"),
			p("MBBS", "medicine"), p("BDS", "medicine"), p("BAMS", "medicine"), p("BHMS", "medicine"), p("BPT (Physiotherapy)", "medicine"),
			p("B.Sc Nursing", "medicine"), p("B.Sc Agriculture", "science"), p("BVSc & AH", ""), p("B.Lib", "arts"),
			p("Integrated B.Tech + M.Tech", "engineering"), p("Integrated B.Sc + M.Sc", "science"), p("Integrated MBA", "business"),
		}},
		{Key: "postgraduate", Label: "Postgraduate", Programmes: []TaxProgramme{
			p("M.Tech", "engineering"), p("M.E.", "engineering"), p("M.Sc", "science"), p("MCA", "computing"), p("MBA", "business"), p("PGDM", "business"),
			p("M.Com", "business"), p("MA", "arts"), p("M.Arch", "design"), p("M.Des", "design"), p("MFA", "design"), p("M.Pharm", "pharmacy"), p("M.Ed", "education"),
			p("LLM", "law"), p("MD", "medicine"), p("MS (Surgery and allied)", "medicine"), p("MDS", "medicine"), p("MPT", "medicine"), p("M.Sc Nursing", "medicine"),
			p("MPH (Public Health)", "medicine"), p("MSW (Social Work)", "arts"), p("M.Lib", "arts"), p("M.Phil", ""), p("PG Diploma", ""),
			p("MS (Research)", "engineering"), p("M.Sc (Research)", "science"),
		}},
		{Key: "doctoral", Label: "Doctoral", Programmes: []TaxProgramme{p("Ph.D.", ""), p("D.Sc.", ""), p("D.Litt.", ""), p("DM / M.Ch (super-speciality)", "medicine"), p("Post-doctoral", "")}},
	},
}

var curatedNames = func() map[string]bool {
	m := map[string]bool{}
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	for _, l := range taxonomy.Levels {
		for _, pr := range l.Programmes {
			m[norm(pr.Name)] = true
		}
	}
	for _, g := range taxonomy.Groups {
		for _, b := range g {
			m[norm(b)] = true
		}
	}
	return m
}()

// isCurated reports whether name is one of the taxonomy's own names. Those are common reference labels and do
// not count against a student's cap on custom entries; free-text ("Other") entries do.
func isCurated(name string) bool {
	return curatedNames[strings.ToLower(strings.Join(strings.Fields(name), " "))]
}

func (h *Handler) taxonomy(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, taxonomy)
}
