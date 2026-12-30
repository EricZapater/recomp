package gamification

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"
)

// ComputeDailyAP calculates today's Action Points (PA) pool from yesterday's real habits.
func ComputeDailyAP(day DayData, targets TargetsInput) (int, []RPGAPSource, int) {
	if day.IsOffDay() || day.IsFlexDay {
		label := "Nit a la taverna (dia lliure)"
		if day.OffDayLabel != "" {
			label = fmt.Sprintf("Nit a la taverna (%s)", day.OffDayLabel)
		}
		return 2, []RPGAPSource{
			{
				Code:   "rest_day",
				Label:  label,
				AP:     2,
				Met:    true,
				Detail: "Descans pactat: +2 PA i recuperació de +15 HP.",
			},
		}, 15
	}

	breakdown := make([]RPGAPSource, 0, 6)
	ap := 0

	// Guaranteed base action
	ap += 1
	breakdown = append(breakdown, RPGAPSource{
		Code:   "base",
		Label:  "Voluntat del viatger",
		AP:     1,
		Met:    true,
		Detail: "Base diària garantida",
	})

	// Steps
	stepsMet := targets.StepsTarget > 0 && day.Steps >= targets.StepsTarget
	stepsAP := 0
	if stepsMet {
		stepsAP = 2
		ap += 2
	}
	stepsDetail := "Sense objectiu"
	if targets.StepsTarget > 0 {
		stepsDetail = fmt.Sprintf("%d / %d passes", day.Steps, targets.StepsTarget)
	}
	breakdown = append(breakdown, RPGAPSource{
		Code:   "steps",
		Label:  "Marxa (passes)",
		AP:     stepsAP,
		Met:    stepsMet,
		Detail: stepsDetail,
	})

	// Macros (kcal + protein)
	kcalOK := day.MealsCount > 0 && targets.KcalTarget > 0 &&
		float64(day.ConsumedKcal) >= float64(targets.KcalTarget)*0.88 &&
		float64(day.ConsumedKcal) <= float64(targets.KcalTarget)*1.12
	protOK := day.MealsCount > 0 && targets.ProteinGTarget > 0 &&
		day.ConsumedProteinG >= float64(targets.ProteinGTarget)*0.90
	macrosAP := 0
	macrosDetail := "Sense àpats registrats"
	if kcalOK && protOK {
		macrosAP = 2
		macrosDetail = fmt.Sprintf("%d kcal i %.0fg proteïna", day.ConsumedKcal, day.ConsumedProteinG)
	} else if kcalOK {
		macrosAP = 1
		macrosDetail = fmt.Sprintf("Kcal en rang (%d kcal)", day.ConsumedKcal)
	} else if protOK {
		macrosAP = 1
		macrosDetail = fmt.Sprintf("Proteïna assolida (%.0fg)", day.ConsumedProteinG)
	} else if day.MealsCount > 0 {
		macrosDetail = fmt.Sprintf("%d kcal · %.0fg prot", day.ConsumedKcal, day.ConsumedProteinG)
	}
	ap += macrosAP
	breakdown = append(breakdown, RPGAPSource{
		Code:   "macros",
		Label:  "Provisions (macros)",
		AP:     macrosAP,
		Met:    macrosAP > 0,
		Detail: macrosDetail,
	})

	// Strength
	strMet := day.StrengthWorkouts > 0
	strAP := 0
	strDetail := "Cap sessió ahir"
	if strMet {
		strAP = 2
		ap += 2
		if day.StrengthWorkouts == 1 {
			strDetail = "1 sessió de força"
		} else {
			strDetail = fmt.Sprintf("%d sessions de força", day.StrengthWorkouts)
		}
	}
	breakdown = append(breakdown, RPGAPSource{
		Code:   "strength",
		Label:  "Forja (força)",
		AP:     strAP,
		Met:    strMet,
		Detail: strDetail,
	})

	// Cardio
	cardioMet := day.CardioWorkouts > 0
	cardioAP := 0
	cardioDetail := "Cap sessió ahir"
	if cardioMet {
		cardioAP = 2
		ap += 2
		if day.CardioWorkouts == 1 {
			cardioDetail = "1 sessió de cardio"
		} else {
			cardioDetail = fmt.Sprintf("%d sessions de cardio", day.CardioWorkouts)
		}
	}
	breakdown = append(breakdown, RPGAPSource{
		Code:   "cardio",
		Label:  "Resistència (cardio)",
		AP:     cardioAP,
		Met:    cardioMet,
		Detail: cardioDetail,
	})

	// Sleep
	sleepMet := day.SleepMinutes != nil && *day.SleepMinutes >= 420
	sleepAP := 0
	sleepDetail := "Sense dada de son"
	if day.SleepMinutes != nil {
		hrs := float64(*day.SleepMinutes) / 60.0
		sleepDetail = fmt.Sprintf("%.1fh de son", hrs)
		if sleepMet {
			sleepAP = 1
			ap += 1
		}
	}
	breakdown = append(breakdown, RPGAPSource{
		Code:   "sleep",
		Label:  "Descans (son ≥7h)",
		AP:     sleepAP,
		Met:    sleepMet,
		Detail: sleepDetail,
	})

	if ap < RPGMinAP {
		ap = RPGMinAP
	}
	if ap > RPGMaxAP {
		ap = RPGMaxAP
	}
	return ap, breakdown, 0
}

// SceneTypeFor determines the structural scene type inside a 6-scene chapter.
func SceneTypeFor(sceneNum int) string {
	switch sceneNum {
	case 1:
		return RPGSceneExploration
	case 2:
		return RPGSceneCouncil
	case 3:
		return RPGSceneCombat
	case 4:
		return RPGSceneCamp
	case 5:
		return RPGSceneCouncil
	default:
		return RPGSceneBoss
	}
}

// NormalizeRPGStat canonicalizes stat codes to STR, END, VIT, REC, or INT.
func NormalizeRPGStat(stat string) string {
	switch strings.ToUpper(strings.TrimSpace(stat)) {
	case "STR":
		return "STR"
	case "END":
		return "END"
	case "VIT":
		return "VIT"
	case "REC":
		return "REC"
	case "INT":
		return "INT"
	default:
		return "STR"
	}
}

// StatScoreFromProfile extracts a real-habit stat score (0..100) from Profile.
func StatScoreFromProfile(p Profile, stat string) int {
	switch NormalizeRPGStat(stat) {
	case "STR":
		return p.STR
	case "END":
		return p.END
	case "VIT":
		return p.VIT
	case "REC":
		return p.REC
	case "INT":
		return p.INT
	default:
		return StatDefaultScore
	}
}

// StatModifier computes the d20 modifier from real-habit stats, equipped inventory items, and active scars.
func StatModifier(p Profile, c *RPGCampaign, stat string) int {
	norm := NormalizeRPGStat(stat)
	score := StatScoreFromProfile(p, norm)
	base := int(math.Round(float64(score-45) / 8.0))
	if base < -3 {
		base = -3
	}
	if base > 7 {
		base = 7
	}

	itemBonus := 0
	scarPenalty := 0
	if c != nil {
		for _, it := range c.Inventory {
			if NormalizeRPGStat(it.StatBonus) == norm {
				itemBonus += it.Bonus
			}
		}
		if itemBonus > 3 {
			itemBonus = 3
		}
		for _, sc := range c.Scars {
			if NormalizeRPGStat(sc.StatPenalty) == norm {
				scarPenalty += 1
			}
		}
		if scarPenalty > 2 {
			scarPenalty = 2
		}
	}
	return base + itemBonus - scarPenalty
}

// EstimatedSuccessPct calculates the exact percentage probability (5% increments) of beating difficulty on a d20.
func EstimatedSuccessPct(difficulty, statBonus int) int {
	wins := 0
	for r := 1; r <= 20; r++ {
		if r == 20 || (r != 1 && r+statBonus >= difficulty) {
			wins++
		}
	}
	return wins * 5
}

// EnrichTurnOptions fills UI-facing EstimatedSuccessPct and Locked fields for every option on a turn.
func EnrichTurnOptions(turn *RPGTurn, p Profile, c *RPGCampaign) {
	if turn == nil {
		return
	}
	for i := range turn.Options {
		opt := &turn.Options[i]
		opt.Stat = NormalizeRPGStat(opt.Stat)
		bonus := StatModifier(p, c, opt.Stat)
		opt.EstimatedSuccessPct = EstimatedSuccessPct(opt.Difficulty, bonus)
		opt.Locked = opt.CostAP > turn.APEarned
	}
}

func defaultScarForStat(stat string) RPGScar {
	switch NormalizeRPGStat(stat) {
	case "STR":
		return RPGScar{Name: "Esquinç d'espatlla", StatPenalty: "STR", Description: "Un cop dur ha debilitat el braç de l'espasa."}
	case "END":
		return RPGScar{Name: "Alè gelat", StatPenalty: "END", Description: "El fred dels fjords pesa en cada marxa."}
	case "VIT":
		return RPGScar{Name: "Febre de cendra", StatPenalty: "VIT", Description: "La fatiga del camí minva la teva resistència."}
	case "REC":
		return RPGScar{Name: "Malsons del drac", StatPenalty: "REC", Description: "Costa recuperar forces vora el foc del campament."}
	default:
		return RPGScar{Name: "Dubte del consell", StatPenalty: "INT", Description: "La desconfiança entre cases nubla el judici."}
	}
}

func addFactionReputation(c *RPGCampaign, factionID string, delta int) string {
	if c == nil || factionID == "" || delta == 0 {
		return ""
	}
	for i := range c.Factions {
		if c.Factions[i].ID == factionID {
			c.Factions[i].Reputation += delta
			RefreshFactionStandings(c.Factions)
			return c.Factions[i].Name
		}
	}
	return ""
}

func addInventoryItem(c *RPGCampaign, itemName, stat, origin string) bool {
	trimmed := strings.TrimSpace(itemName)
	if c == nil || trimmed == "" {
		return false
	}
	for _, existing := range c.Inventory {
		if strings.EqualFold(existing.Name, trimmed) {
			return false
		}
	}
	bonus := 1
	if len(c.Inventory) >= RPGMaxInventory {
		return false
	}
	c.Inventory = append(c.Inventory, RPGItem{
		Name:      trimmed,
		StatBonus: NormalizeRPGStat(stat),
		Bonus:     bonus,
		Origin:    origin,
	})
	return true
}

// ResolveTurnAction executes the player's single daily action deterministically.
// Chapters and scenes NEVER repeat on failure: complications advance the plot with scars, HP loss, or faction shifts.
func ResolveTurnAction(c *RPGCampaign, p Profile, turn *RPGTurn, optionID string, rollFn func() int) error {
	if turn.PlayedAt != nil {
		return ErrRPGTurnAlreadyPlayed
	}
	normID := strings.ToUpper(strings.TrimSpace(optionID))
	var chosen *RPGOption
	for i := range turn.Options {
		if strings.ToUpper(turn.Options[i].ID) == normID {
			chosen = &turn.Options[i]
			break
		}
	}
	if chosen == nil {
		return ErrRPGOptionNotFound
	}
	if chosen.CostAP > turn.APEarned {
		return ErrRPGInsufficientAP
	}

	var roll int
	if rollFn != nil {
		roll = rollFn()
	} else {
		roll = rand.Intn(20) + 1
	}
	if roll < 1 {
		roll = 1
	}
	if roll > 20 {
		roll = 20
	}

	stat := NormalizeRPGStat(chosen.Stat)
	statBonus := StatModifier(p, c, stat)
	total := roll + statBonus

	var outcome string
	switch {
	case roll == 20 || total >= chosen.Difficulty+5:
		outcome = RPGOutcomeCritical
	case roll != 1 && total >= chosen.Difficulty:
		outcome = RPGOutcomeSuccess
	default:
		outcome = RPGOutcomeComplication
	}

	deltas := &RPGStateDeltas{}
	var resText string

	switch outcome {
	case RPGOutcomeCritical:
		deltas.GoldDelta = 18
		c.Gold += 18
		heal := 10
		if c.HP+heal > c.MaxHP {
			heal = c.MaxHP - c.HP
		}
		c.HP += heal
		deltas.HPDelta = heal
		if chosen.FactionID != "" {
			deltas.FactionID = chosen.FactionID
			deltas.FactionDelta = 10
			deltas.FactionName = addFactionReputation(c, chosen.FactionID, 10)
		}
		if len(c.Scars) > 0 {
			deltas.ScarHealed = c.Scars[0].Name
			c.Scars = c.Scars[1:]
		}
		if chosen.LootItem != "" && addInventoryItem(c, chosen.LootItem, stat, turn.Location) {
			deltas.ItemGained = chosen.LootItem
		}
		resText = chosen.SuccessText
		if deltas.ScarHealed != "" {
			resText += fmt.Sprintf(" A més, la teva gesta tanca la ferida «%s».", deltas.ScarHealed)
		}

	case RPGOutcomeSuccess:
		deltas.GoldDelta = 10
		c.Gold += 10
		if turn.SceneType == RPGSceneCamp {
			heal := 6
			if c.HP+heal > c.MaxHP {
				heal = c.MaxHP - c.HP
			}
			c.HP += heal
			deltas.HPDelta = heal
		}
		if chosen.FactionID != "" {
			deltas.FactionID = chosen.FactionID
			deltas.FactionDelta = 5
			deltas.FactionName = addFactionReputation(c, chosen.FactionID, 5)
		}
		if chosen.CostAP >= 4 && chosen.LootItem != "" && addInventoryItem(c, chosen.LootItem, stat, turn.Location) {
			deltas.ItemGained = chosen.LootItem
		}
		resText = chosen.SuccessText

	default: // complication — never repeat chapter
		dmg := 12
		if turn.SceneType == RPGSceneBoss {
			dmg = 18
		}
		c.HP -= dmg
		deltas.HPDelta = -dmg
		if c.HP <= 0 {
			c.HP = RPGRescueHP
			deltas.Rescued = true
		}
		deltas.GoldDelta = 3
		c.Gold += 3
		if chosen.FactionID != "" {
			deltas.FactionID = chosen.FactionID
			deltas.FactionDelta = -5
			deltas.FactionName = addFactionReputation(c, chosen.FactionID, -5)
		}
		var scar RPGScar
		if strings.TrimSpace(chosen.ScarOnFail) != "" {
			scar = RPGScar{
				Name:        strings.TrimSpace(chosen.ScarOnFail),
				StatPenalty: stat,
				Description: fmt.Sprintf("Marca deixada a %s.", turn.Location),
				CreatedDate: turn.TurnDate,
			}
		} else {
			scar = defaultScarForStat(stat)
			scar.CreatedDate = turn.TurnDate
		}
		if len(c.Scars) >= RPGMaxScars {
			c.Scars = c.Scars[1:]
		}
		c.Scars = append(c.Scars, scar)
		deltas.ScarAdded = scar.Name
		resText = chosen.FailText
		if deltas.Rescued {
			resText += " Els teus companys t'arrosseguen fora del perill just a temps: quedes malferit (25 HP), però la marxa continua."
		}
	}

	// Always advance campaign forward (no repeated chapters)
	c.TurnsPlayed++
	c.SceneNumber++
	if c.SceneNumber > RPGChapterScenes {
		c.SceneNumber = 1
		c.ChapterNumber++
		deltas.ChapterCompleted = true
		bonusHeal := 20
		if c.HP+bonusHeal > c.MaxHP {
			bonusHeal = c.MaxHP - c.HP
		}
		c.HP += bonusHeal
		deltas.HPDelta += bonusHeal
	}
	if c.ChapterNumber > RPGSagaChapters {
		c.ChapterNumber = 1
		c.SagaNumber++
		deltas.SagaCompleted = true
		c.HP = c.MaxHP
	}

	now := time.Now().UTC()
	chosenID := chosen.ID
	turn.ChosenOptionID = &chosenID
	turn.RollD20 = &roll
	turn.StatUsed = &stat
	turn.StatBonus = &statBonus
	turn.TotalRoll = &total
	diff := chosen.Difficulty
	turn.Difficulty = &diff
	turn.Outcome = &outcome
	turn.ResolutionNarrative = &resText
	turn.StateDeltas = deltas
	turn.PlayedAt = &now
	return nil
}

// BuildDeterministicFallbackTurn constructs a Catalan RPG turn when AI providers are unavailable.
func BuildDeterministicFallbackTurn(c *RPGCampaign, p Profile, ap int, breakdown []RPGAPSource, turnDate, sourceDate string) RPGTurn {
	ch := ChapterInfoFor(c.ChapterNumber)
	sceneType := SceneTypeFor(c.SceneNumber)

	var title, location, narrative string
	var enemy *RPGEnemy

	switch c.ChapterNumber {
	case 1:
		location = "Costa de Gel · Fiord de Skall"
		switch sceneType {
		case RPGSceneExploration:
			title = "Petjades entre la boira del fiord"
			narrative = "Un vent carregat de sal i cendra sacseja els escuts de la Companyia mentre baixeu dels drakkars. Astrid assenyala una columna de fum gris més enllà del pas gelat: el Clan Llop de Gel es prepara per a una emboscada o un pacte desesperat.\n\nTheron detecta dues rutes: un sender elevat batut pel vent i una cova antiga gravada amb runes que Kaelen diu reconèixer."
		case RPGSceneCouncil:
			title = "El fogó dels juraments trencats"
			narrative = "Dins la sala llarga de fusta fosca, tres emissaris discuteixen sobre una taula de pedra mentre la neu s'acumula a la porta. El Clan Llop de Gel reclama provisions; la Casa Corb d'Or ofereix plata a canvi de silenci.\n\nEls ulls de tots es giren cap a tu: la decisió que prenguis avui marcarà qui marxarà al vostre costat cap a Pedra Grisa."
		case RPGSceneCombat:
			title = "Rondaires del fred a la vall"
			narrative = "Abans que s'apagui la lluna, una patrulla d'exploradors d'escarcha talla el sender amb destrals i llances curtes. El seu cap crida un desafiament en llengua antiga mentre Astrid aixeca el mur d'escuts.\n\nNo hi ha marge per dubtar: o obriu bretxa amb força, o trenqueu la seva formació abans que arribin reforços."
			enemy = &RPGEnemy{Name: "Patrulla del Llop d'Escarcha", Threat: "Tanca el pas amb llances i fred", HP: 60}
		case RPGSceneCamp:
			title = "Vora el foc de les runes"
			narrative = "Una treva breu permet aixecar tendes sota el refugi d'un penya-segat. Kaelen neteja una pedra rúnica esquerdada mentre la Companyia comparteix pa sec i històries de batalles antigues.\n\nÉs el moment d'enfortir el cos, reparar l'equip o guanyar-se la confiança dels companys abans del tram final del fiord."
		default:
			title = "El desafiament de Jarl Skall"
			narrative = "Sobre el pont glaçat que corona el fiord, Jarl Skall espera amb el seu llop blanc d'escarcha. El seu jurament amb la Corona de Cendra el condemna a barrar-vos el pas, però en la seva mirada hi ha el pes d'un hivern massa llarg.\n\nEl resultat d'aquest encontre obrirà el camí cap al Consell dels Tres Trons."
			enemy = &RPGEnemy{Name: "Jarl Skall i el Llop d'Escarcha", Threat: "Assalt ferotge de doble fulla", HP: 90}
		}
	case 2:
		location = "Fortalesa de Pedra Grisa"
		switch sceneType {
		case RPGSceneCombat:
			title = "Ombres als passadissos de pedra"
			narrative = "La traïció arriba sense trompetes: mercenaris amb capa negra us encerclen al pati interior sota la pluja fina. Algú del consell no vol que les proves de Kaelen arribin a la cambra dels Jarls.\n\nEls ferros ressonen contra el basalt mentre busqueu sortir d'aquesta trampa sense perdre el pergamí antic."
			enemy = &RPGEnemy{Name: "Sicaris del Corb Negre", Threat: "Atac sorprenent amb dagues enverinades", HP: 70}
		case RPGSceneBoss:
			title = "La conjura del Corb Negre"
			narrative = "Les campanes de Pedra Grisa sonen a mitjanit: el consell s'ha dividit i un senyor traïdor exigeix arrestar l'Orde de la Llança d'Argent. Les espases es desen entre taules de banquet i banderes d'or.\n\nSi mantens el pols ferm, les portes del Bosc de Cendra s'obriran amb nous aliats."
			enemy = &RPGEnemy{Name: "Lord Varen el Conjura", Threat: "Guàrdia personal i pacte fosc", HP: 95}
		default:
			title = "Intriga al Consell dels Tres Trons"
			narrative = "Sota voltes altes il·luminades per brasers, representants del Clan Llop de Gel, la Casa Corb d'Or i l'Orde de la Llança d'Argent es mesuren amb paraules esmolades.\n\nUna sola aliança mal calculada pot costar-vos l'entrada al Pas de les Runes."
		}
	case 3:
		location = "Bosc de Cendra · Pas de les Runes"
		switch sceneType {
		case RPGSceneBoss:
			title = "El Guardià de Pedra Antiga"
			narrative = "D'entre la boira volcànica s'alça un colós tallat en granit i runes vermelles, despertat pels ecos del passat. Les seves mans pesades colpegen el terra i fan tremolar els arbres cremats.\n\nDarrere seu espera el camí ascendent cap al Cim del Foc Fred."
			enemy = &RPGEnemy{Name: "Guardià de Pedra Antiga", Threat: "Cops sísmics i armadura rúnica", HP: 110}
		case RPGSceneCombat:
			title = "Bèsties entre la cendra"
			narrative = "Les cendres cauen com neu grisa mentre ombres àgils ronden els troncs morts. Theron xiula per avisar: una llopada marcada pel foc antic ha ensumat el vostre rastre.\n\nCal mantenir el cap fred i protegir Kaelen mentre completa el segellat del pas."
			enemy = &RPGEnemy{Name: "Horda de Cendra", Threat: "Assetjament ràpid des de la boira", HP: 75}
		default:
			title = "Runes oblidades sota la cendra"
			narrative = "El Bosc de Cendra guarda secrets anteriors a la primera corona. Columnes mig soterrades brillen suaument quan Kaelen hi acosta la mà, però cada passa deixa empremtes pesades i l'aire crema als pulmons.\n\nEscolliu amb cura com conservar forces abans d'enfrontar el guardià del pas."
		}
	default:
		location = "Cim del Foc Fred · Niuer d'Obsidiana"
		switch sceneType {
		case RPGSceneBoss:
			title = "El vol de Vaelgor d'Obsidiana"
			narrative = "Les ales immenses de Vaelgor tapen les estrelles sobre la muntanya. L'aire s'omple d'un fred cortant i guspires negres mentre el drac rugeix sobre les ruïnes de la corona antiga.\n\nTota la saga culmina en aquesta sola jugada: l'honor del nord, els pactes del consell i el foc de la Companyia respondran amb tu."
			enemy = &RPGEnemy{Name: "Vaelgor, el Drac d'Obsidiana", Threat: "Alè de foc fred i urpes d'acer", HP: 140}
		case RPGSceneCamp:
			title = "L'última vigília abans del cim"
			narrative = "La neu cobreix l'entrada del niuer mentre el vent udola com un corn de guerra. Ningú parla gaire: Astrid esmola la destral, Theron vigila el cel i Kaelen tanca el llibre de runes.\n\nEl descans i la determinació d'aquesta nit decidiran com arribeu a l'encontre final."
		default:
			title = "Ascens pel camí del Foc Fred"
			narrative = "El sender s'estreteix entre agulles d'obsidiana que tallen com vidre. Cada buf de vent porta el ressò profund del drac que dorm al cràter superior.\n\nCal superar el tram final sense perdre la cohesió de la Companyia."
		}
	}

	yesterdayHook := "Avui avances amb la determinació habitual de la teva marxa."
	if ap >= 7 {
		yesterdayHook = "Ahir vas complir com un veritable heroi del nord: arribes al torn amb una força fora del comú."
	} else if ap >= 4 {
		yesterdayHook = "El bon ritme d'ahir t'aporta energia tàctica per afrontar decisions ambicioses."
	} else if ap <= 2 {
		yesterdayHook = "Ahir va ser una jornada exigent o de descans: cal jugar amb prudència i cap fred."
	}

	options := []RPGOption{
		{
			ID:          "A",
			Label:       "Avançar amb prudència i cobrir la rereguarda",
			Description: "Mantenir el pas segur al costat de Theron i observar abans d'actuar.",
			CostAP:      1,
			Stat:        "VIT",
			Difficulty:  10,
			Risk:        "low",
			FactionID:   "",
			SuccessText: "La vostra cautela dóna fruit: eviteu el perill principal i guanyeu terreny ferm cap al següent tram de " + ch.Region + ".",
			FailText:    "La boira us juga una mala passada i rebeu un desgast inesperat, però aconseguiu sortir-ne i continuar la marxa.",
			RewardHint:  "Opció segura (1 PA) · +Or lleu",
			LootItem:    "",
			ScarOnFail:  "Fatiga del camí",
		},
		{
			ID:          "B",
			Label:       "Negociar o llegir les runes del terreny",
			Description: "Kaelen interpreta els signes antics per obtenir un avantatge estratègic.",
			CostAP:      2,
			Stat:        "INT",
			Difficulty:  12,
			Risk:        "medium",
			FactionID:   RPGFactionGoldenCrow,
			SuccessText: "Les paraules justes i el coneixement rúnic inclinen la balança: la Casa Corb d'Or reconeix la teva astúcia i us cedeix pas.",
			FailText:    "L'emissari sospita de les vostres intencions i la negociació es trenca amb tensió; seguiu avançant, però amb menys suport.",
			RewardHint:  "+Reputació Casa Corb d'Or",
			LootItem:    "",
			ScarOnFail:  "Desconfiança noble",
		},
		{
			ID:          "C",
			Label:       "Forçar la marxa i flanquejar el perill",
			Description: "Dirigir una maniobra ràpida de resistència per sorprendre els rivals.",
			CostAP:      4,
			Stat:        "END",
			Difficulty:  13,
			Risk:        "medium",
			FactionID:   RPGFactionWolfClan,
			SuccessText: "La vostra resistència deixa enrere el perill! El Clan Llop de Gel admira la gesta i deixa a les vostres mans un talismà útil per al camí.",
			FailText:    "El terreny dur us passa factura durant el flanqueig; us obriu camí igualment, però amb el cos castigat per la travessa.",
			RewardHint:  "+Reputació Llop de Gel · Possible relíquia",
			LootItem:    "Bota de Marxa del Fiord",
			ScarOnFail:  "Alè gelat",
		},
		{
			ID:          "D",
			Label:       "Cop decisiu en nom de la Llança d'Argent",
			Description: "Carregar al capdavant amb Astrid per segellar el destí d'aquesta escena.",
			CostAP:      6,
			Stat:        "STR",
			Difficulty:  15,
			Risk:        "high",
			FactionID:   RPGFactionSilverLance,
			SuccessText: "Amb un crit de guerra que ressona per tota la vall, trenqueu la resistència de cop! L'Orde de la Llança d'Argent us honra amb una relíquia antiga.",
			FailText:    "L'embat és ferotge i l'enemic respon amb duresa, deixant una marca profunda; malgrat tot, la bretxa queda oberta i avanceu.",
			RewardHint:  "+Gran reputació Llança d'Argent · Relíquia",
			LootItem:    "Runa de la Corona de Cendra",
			ScarOnFail:  "Cicatriu d'acer antic",
		},
	}

	turn := RPGTurn{
		UserID:        c.UserID,
		TurnDate:      turnDate,
		SourceDate:    sourceDate,
		SagaNumber:    c.SagaNumber,
		ChapterNumber: c.ChapterNumber,
		SceneNumber:   c.SceneNumber,
		SceneType:     sceneType,
		Location:      location,
		Title:         title,
		Narrative:     narrative,
		YesterdayHook: yesterdayHook,
		Enemy:         enemy,
		APEarned:      ap,
		APBreakdown:   breakdown,
		Options:       options,
		AIProvider:    "fallback",
	}
	EnrichTurnOptions(&turn, p, c)
	return turn
}
