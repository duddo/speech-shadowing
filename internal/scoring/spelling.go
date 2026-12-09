package scoring

import "strings"

// British and US spelling (D35): both texts are written the US way before
// comparing, as speech-to-text may write either. The lists are of common
// words, in families that follow a rule, plus the rest one by one.

// usSpelling returns the US spelling of a British word, or the word.
func usSpelling(w string) string {
	if us, ok := britishWords[w]; ok {
		return us
	}
	// "-our" → "-or", with whatever follows: "colourful" → "colorful".
	for _, stem := range ourStems {
		if rest, ok := strings.CutPrefix(w, stem); ok {
			return strings.TrimSuffix(stem, "ur") + "r" + rest
		}
	}
	return w
}

var ourStems = []string{
	"ardour", "armour", "behaviour", "candour", "clamour", "colour", "demeanour", "endeavour",
	"favour", "flavour", "harbour", "honour", "humour", "labour", "neighbour", "odour", "parlour",
	"rigour", "rumour", "saviour", "savour", "splendour", "tumour", "valour", "vapour", "vigour",
}

// britishWords maps a British spelling to the US one.
var britishWords = func() map[string]string {
	m := map[string]string{}
	// "-re" → "-er": "centre", "centres", "centred", "centring".
	for _, b := range []string{"calibre", "centimetre", "centre", "fibre", "kilometre", "litre", "lustre",
		"meagre", "metre", "millimetre", "sabre", "sombre", "spectre", "theatre"} {
		stem := strings.TrimSuffix(b, "re")
		us := stem + "er"
		m[b], m[b+"s"], m[stem+"red"], m[stem+"ring"] = us, us+"s", us+"ed", us+"ing"
	}
	// "-ise" → "-ize" and "-yse" → "-yze", with their forms:
	// "organise", "organised", "organisation"…
	for _, b := range []string{"agonise", "analyse", "apologise", "authorise", "catalyse", "categorise",
		"characterise", "civilise", "colonise", "criticise", "customise", "emphasise", "energise",
		"familiarise", "fantasise", "finalise", "generalise", "globalise", "harmonise", "hospitalise",
		"hypnotise", "idolise", "immunise", "jeopardise", "legalise", "localise", "maximise", "memorise",
		"minimise", "mobilise", "modernise", "neutralise", "normalise", "optimise", "organise",
		"paralyse", "patronise", "penalise", "personalise", "popularise", "prioritise", "publicise",
		"realise", "recognise", "revolutionise", "scrutinise", "socialise", "specialise", "stabilise",
		"standardise", "sterilise", "summarise", "symbolise", "sympathise", "utilise", "visualise"} {
		root := strings.TrimSuffix(b, "se") // "organi", "analy"
		for _, suffix := range []string{"e", "es", "ed", "ing", "er", "ers", "ation", "ations", "able"} {
			m[root+"s"+suffix] = root + "z" + suffix
		}
	}
	// A doubled "l" before an ending: "travelled" → "traveled".
	for _, b := range []string{"cancel", "channel", "counsel", "dial", "duel", "fuel", "funnel", "label",
		"level", "marvel", "model", "panel", "pedal", "quarrel", "rival", "shovel", "signal", "snorkel",
		"total", "travel", "tunnel", "unravel", "yodel"} {
		for _, ending := range []string{"ed", "ing", "er", "ers"} {
			m[b+"l"+ending] = b + ending
		}
	}
	for _, pair := range []string{
		"aeroplane airplane", "aeroplanes airplanes", "ageing aging", "aluminium aluminum",
		"anaemia anemia", "anaesthetic anesthetic", "analogue analog", "artefact artifact",
		"artefacts artifacts", "axe ax", "benefitted benefited", "benefitting benefiting",
		"burnt burned", "catalogue catalog", "catalogues catalogs", "cheque check", "cheques checks",
		"cosy cozy", "defence defense", "dialogue dialog", "dialogues dialogs", "doughnut donut",
		"doughnuts donuts", "draught draft", "draughts drafts", "dreamt dreamed",
		"encyclopaedia encyclopedia", "enrol enroll", "enrolment enrollment", "enrols enrolls",
		"focussed focused", "focussing focusing", "fulfil fulfill", "fulfilment fulfillment",
		"fulfils fulfills", "grey gray", "greyish grayish", "greys grays", "instalment installment",
		"jewellery jewelry", "judgement judgment", "judgements judgments", "kerb curb",
		"acknowledgement acknowledgment", "learnt learned", "leapt leaped", "licence license",
		"licences licenses", "manoeuvre maneuver", "manoeuvres maneuvers", "marvellous marvelous",
		"mould mold", "mouldy moldy", "moustache mustache", "offence offense", "offences offenses",
		"paediatrician pediatrician", "plough plow", "ploughs plows", "practise practice",
		"practised practiced", "practises practices", "practising practicing", "pretence pretense",
		"programme program", "programmes programs", "pyjamas pajamas", "sceptic skeptic",
		"sceptical skeptical", "skilful skillful", "smoulder smolder", "spelt spelled",
		"spilt spilled", "storey story", "storeys stories", "sulphur sulfur", "tyre tire",
		"tyres tires", "wilful willful", "woollen woolen", "yoghurt yogurt",
	} {
		british, us, _ := strings.Cut(pair, " ")
		m[british] = us
	}
	return m
}()
