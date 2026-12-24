/** A long, realistic note: what people will read here, with everything markdown can do. */
export const SAMPLE = `# Badezimmer im ersten Stock

Das alte Bad kommt komplett raus: Wanne, Fliesen, Vorwand. Übrig bleiben nur die Leitungen in der Außenwand, und selbst die schauen wir uns vorher an. Geplant sind **drei Wochen im Februar**, solange duschen wir bei den Nachbarn. Fragen bitte an @Maja Honig, die Elektrik macht @Willi Wachs.

## Was schon feststeht

- Bodengleiche Dusche statt Wanne, 90 × 120 cm
- Wände nur im Nassbereich gefliest, der Rest bekommt Kalkputz
  - Farbton: *Warmweiß*, nicht ~~Reinweiß~~
  - Der Putz braucht zwei Tage zwischen den Schichten
- Handtuchheizkörper an die Türseite, siehe BAD-12

## Reihenfolge

1. Wasser abstellen und **Eckventile prüfen**
2. Wanne und Fliesen raus, Schutt in den Container
3. Rohinstallation
   1. Abfluss für die Dusche tiefer legen
   2. Leitungen für das Waschbecken versetzen
4. Abdichten, dann erst fliesen

> Beim Abdichten nicht sparen: zwei Anstriche, in den Ecken Dichtband. Der Fliesenleger hat gesagt, das ist die Stelle, an der es später feucht wird.

### Checkliste vor dem Start

- [x] Container bestellt
- [x] Nachbarn Bescheid gesagt
- [ ] Fliesen abholen (BAD-3), 14 Pakete, **zwei Personen**
- [ ] Bautür mit Reißverschluss einbauen
  - [x] Folie gekauft
  - [ ] Klebeband, das auf Raufaser hält
- [ ] Heizung im Bad abdrehen

## Was es kostet

| Posten | Menge | Preis | Status |
|---|--:|--:|:-:|
| Bodenfliesen Feinsteinzeug, 60 × 60 | 6 m² | 239,40 € | bestellt |
| Wandfliesen Metro, weiß glänzend | 9 m² | 206,10 € | offen |
| Duschrinne 90 cm mit Siphon | 1 | 129,00 € | gekauft |
| Dichtanstrich und Dichtband | 1 Set | 74,95 € | offen |

Preise vom 12. Dezember, verglichen auf https://www.example.org/fliesen/feinsteinzeug-betonoptik-60x60 (ohne Lieferung[^1])

## So soll es aussehen

![Entwurf mit Dusche links](/og-image.png)

Und drei Varianten für die Nische:

![Nische hell](/icon-512.png)
![Nische dunkel](/og-image.png)
![Nische mit Holz](/icon-192.png)

## Lüfter

Der Lüfter hängt am ESP und läuft nach, bis die Feuchte unter 60 % ist. Der Wert steht in \`humidity_target\`, neu laden mit <kbd>Strg</kbd> + <kbd>R</kbd>.

\`\`\`yaml
# Badlüfter mit Nachlauf
fan:
  - platform: speed
    name: "Lüfter Bad"
    output: fan_pwm
    speed_count: 3
    restore_mode: ALWAYS_OFF   # nach Stromausfall aus
\`\`\`

---

Mehr dazu in der [Anleitung zum Abdichten](https://www.example.org/abdichten).

[^1]: Lieferung kostet 49 € extra, ab 500 € ist sie frei.
`;

export const NOTE =
	'Der Elektriker kommt **Dienstag um 8**, @Willi Wachs lässt ihn rein.\n\n- Sicherung vorher raus\n- Plan liegt auf dem Herd, siehe BAD-4';
