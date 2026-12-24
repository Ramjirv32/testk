package collegesvc

import (
	"context"
	"time"

	"gobackend/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Currency master.
//
// The site converts fees for every country it lists, but the header selector
// should stay short. `display` marks the currencies the public dropdown
// offers; everything else exists for conversion only. Rates are "units per
// 1 USD" and are filled daily from open.er-api.com
// (controllers/college/currency_controller.go) — rows are inserted with rate
// 0 and an admin-edited row is never overwritten.

type currencySeedRow struct {
	Code    string
	Symbol  string
	Display bool
}

// displayCurrencies are the ones shown in the public selector: every unique
// currency of the destination list plus the currencies the scraped fee tables
// are published in.
var displayCurrencies = map[string]bool{
	"GBP": true, "USD": true, "AUD": true, "NZD": true, "CAD": true,
	"EUR": true, "SEK": true, "PLN": true, "CHF": true, "DKK": true,
	"RON": true, "JPY": true, "SGD": true, "CNY": true, "VND": true,
	"MYR": true, "IDR": true, "HUF": true, "AMD": true, "AED": true,
	"INR": true, "PHP": true, "KRW": true, "NOK": true,
	// fee-table currencies
	"DZD": true, "ARS": true, "AZN": true, "BHD": true, "BDT": true, "BYN": true,
}

// supportedCurrencies covers every ISO 4217 currency used by the country map
// below. Unknown symbols fall back to the ISO code.
var supportedCurrencies = []currencySeedRow{
	{"AED", "د.إ", false},
	{"AFN", "؋", false},
	{"ALL", "L", false},
	{"AMD", "֏", false},
	{"AOA", "Kz", false},
	{"ARS", "AR$", false},
	{"AUD", "A$", false},
	{"AWG", "ƒ", false},
	{"AZN", "₼", false},
	{"BAM", "KM", false},
	{"BBD", "Bds$", false},
	{"BDT", "৳", false},
	{"BGN", "лв", false},
	{"BHD", "BD", false},
	{"BIF", "FBu", false},
	{"BMD", "BD$", false},
	{"BND", "B$", false},
	{"BOB", "Bs", false},
	{"BRL", "R$", false},
	{"BSD", "B$", false},
	{"BTN", "Nu.", false},
	{"BWP", "P", false},
	{"BYN", "Br", false},
	{"BZD", "BZ$", false},
	{"CAD", "C$", false},
	{"CDF", "FC", false},
	{"CHF", "CHF", false},
	{"CLP", "CLP$", false},
	{"CNY", "¥", false},
	{"COP", "COL$", false},
	{"CRC", "₡", false},
	{"CUP", "₱", false},
	{"CVE", "Esc", false},
	{"CZK", "Kč", false},
	{"DJF", "Fdj", false},
	{"DKK", "kr", false},
	{"DOP", "RD$", false},
	{"DZD", "DA", false},
	{"EGP", "E£", false},
	{"ERN", "Nfk", false},
	{"ETB", "Br", false},
	{"EUR", "€", false},
	{"FJD", "FJ$", false},
	{"GBP", "£", false},
	{"GEL", "₾", false},
	{"GHS", "₵", false},
	{"GMD", "D", false},
	{"GNF", "FG", false},
	{"GTQ", "Q", false},
	{"GYD", "G$", false},
	{"HKD", "HK$", false},
	{"HNL", "L", false},
	{"HTG", "G", false},
	{"HUF", "Ft", false},
	{"IDR", "Rp", false},
	{"ILS", "₪", false},
	{"INR", "₹", false},
	{"IQD", "ع.د", false},
	{"IRR", "﷼", false},
	{"ISK", "kr", false},
	{"JMD", "J$", false},
	{"JOD", "JD", false},
	{"JPY", "¥", false},
	{"KES", "KSh", false},
	{"KGS", "с", false},
	{"KHR", "៛", false},
	{"KMF", "CF", false},
	{"KPW", "₩", false},
	{"KRW", "₩", false},
	{"KWD", "KD", false},
	{"KYD", "CI$", false},
	{"KZT", "₸", false},
	{"LAK", "₭", false},
	{"LBP", "L£", false},
	{"LKR", "Rs", false},
	{"LRD", "L$", false},
	{"LSL", "L", false},
	{"LYD", "LD", false},
	{"MAD", "DH", false},
	{"MDL", "L", false},
	{"MGA", "Ar", false},
	{"MKD", "ден", false},
	{"MMK", "K", false},
	{"MNT", "₮", false},
	{"MOP", "MOP$", false},
	{"MRU", "UM", false},
	{"MUR", "₨", false},
	{"MVR", "Rf", false},
	{"MWK", "MK", false},
	{"MXN", "MX$", false},
	{"MYR", "RM", false},
	{"MZN", "MT", false},
	{"NAD", "N$", false},
	{"NGN", "₦", false},
	{"NIO", "C$", false},
	{"NOK", "kr", false},
	{"NPR", "₨", false},
	{"NZD", "NZ$", false},
	{"OMR", "ر.ع.", false},
	{"PAB", "B/.", false},
	{"PEN", "S/", false},
	{"PGK", "K", false},
	{"PHP", "₱", false},
	{"PKR", "₨", false},
	{"PLN", "zł", false},
	{"PYG", "₲", false},
	{"QAR", "ر.ق", false},
	{"RON", "lei", false},
	{"RSD", "дин", false},
	{"RUB", "₽", false},
	{"RWF", "FRw", false},
	{"SAR", "ر.س", false},
	{"SBD", "SI$", false},
	{"SCR", "₨", false},
	{"SDG", "ج.س.", false},
	{"SEK", "kr", false},
	{"SGD", "S$", false},
	{"SLE", "Le", false},
	{"SOS", "Sh", false},
	{"SRD", "Sr$", false},
	{"SSP", "SS£", false},
	{"STN", "Db", false},
	{"SYP", "£S", false},
	{"SZL", "E", false},
	{"THB", "฿", false},
	{"TJS", "SM", false},
	{"TMT", "m", false},
	{"TND", "DT", false},
	{"TOP", "T$", false},
	{"TRY", "₺", false},
	{"TTD", "TT$", false},
	{"TWD", "NT$", false},
	{"TZS", "TSh", false},
	{"UAH", "₴", false},
	{"UGX", "USh", false},
	{"USD", "$", false},
	{"UYU", "$U", false},
	{"UZS", "so'm", false},
	{"VES", "Bs.S", false},
	{"VND", "₫", false},
	{"VUV", "VT", false},
	{"WST", "WS$", false},
	{"XAF", "FCFA", false},
	{"XCD", "EC$", false},
	{"XOF", "CFA", false},
	{"XPF", "₣", false},
	{"YER", "﷼", false},
	{"ZAR", "R", false},
	{"ZMW", "ZK", false},
	{"ZWL", "Z$", false},
}

// countryCurrencies maps every country the portal can list to its ISO code.
// Keys are compared lower-cased with extra whitespace collapsed, so
// "United States", "united states" and "United States of America" all work.
var countryCurrencies = map[string]string{
	"afghanistan": "AFN", "albania": "ALL", "algeria": "DZD", "andorra": "EUR",
	"angola": "AOA", "antigua and barbuda": "XCD", "argentina": "ARS", "armenia": "AMD",
	"aruba": "AWG", "australia": "AUD", "austria": "EUR", "azerbaijan": "AZN",
	"bahamas": "BSD", "bahrain": "BHD", "bangladesh": "BDT", "barbados": "BBD",
	"belarus": "BYN", "belgium": "EUR", "belize": "BZD", "benin": "XOF",
	"bhutan": "BTN", "bolivia": "BOB", "bosnia and herzegovina": "BAM", "botswana": "BWP",
	"brazil": "BRL", "brunei": "BND", "brunei darussalam": "BND", "bulgaria": "BGN",
	"burkina faso": "XOF", "burundi": "BIF", "cambodia": "KHR", "cameroon": "XAF",
	"canada": "CAD", "cape verde": "CVE", "cabo verde": "CVE", "cayman islands": "KYD",
	"central african republic": "XAF", "chad": "XAF", "chile": "CLP", "china": "CNY",
	"colombia": "COP", "comoros": "KMF", "congo": "XAF", "congo (republic)": "XAF",
	"democratic republic of the congo": "CDF", "costa rica": "CRC", "croatia": "EUR",
	"cuba": "CUP", "cyprus": "EUR", "czech republic": "CZK", "czechia": "CZK",
	"denmark": "DKK", "djibouti": "DJF", "dominica": "XCD", "dominican republic": "DOP",
	"ecuador": "USD", "egypt": "EGP", "el salvador": "USD", "equatorial guinea": "XAF",
	"eritrea": "ERN", "estonia": "EUR", "eswatini": "SZL", "swaziland": "SZL",
	"ethiopia": "ETB", "fiji": "FJD", "finland": "EUR", "france": "EUR",
	"french polynesia": "XPF", "gabon": "XAF", "gambia": "GMD", "georgia": "GEL",
	"germany": "EUR", "ghana": "GHS", "greece": "EUR", "grenada": "XCD",
	"guatemala": "GTQ", "guinea": "GNF", "guinea-bissau": "XOF", "guyana": "GYD",
	"haiti": "HTG", "honduras": "HNL", "hong kong": "HKD", "hungary": "HUF",
	"iceland": "ISK", "india": "INR", "indonesia": "IDR", "iran": "IRR",
	"iraq": "IQD", "ireland": "EUR", "israel": "ILS", "italy": "EUR",
	"ivory coast": "XOF", "cote d'ivoire": "XOF", "jamaica": "JMD", "japan": "JPY",
	"jordan": "JOD", "kazakhstan": "KZT", "kenya": "KES", "kiribati": "AUD",
	"kuwait": "KWD", "kyrgyzstan": "KGS", "laos": "LAK", "latvia": "EUR",
	"lebanon": "LBP", "lesotho": "LSL", "liberia": "LRD", "libya": "LYD",
	"liechtenstein": "CHF", "lithuania": "EUR", "luxembourg": "EUR", "macau": "MOP",
	"madagascar": "MGA", "malawi": "MWK", "malaysia": "MYR", "maldives": "MVR",
	"mali": "XOF", "malta": "EUR", "marshall islands": "USD", "mauritania": "MRU",
	"mauritius": "MUR", "mexico": "MXN", "micronesia": "USD", "moldova": "MDL",
	"monaco": "EUR", "mongolia": "MNT", "montenegro": "EUR", "morocco": "MAD",
	"mozambique": "MZN", "myanmar": "MMK", "namibia": "NAD", "nauru": "AUD",
	"nepal": "NPR", "netherlands": "EUR", "new zealand": "NZD", "nicaragua": "NIO",
	"niger": "XOF", "nigeria": "NGN", "north korea": "KPW", "north macedonia": "MKD",
	"norway": "NOK", "oman": "OMR", "pakistan": "PKR", "palau": "USD",
	"palestine": "ILS", "panama": "PAB", "papua new guinea": "PGK", "paraguay": "PYG",
	"peru": "PEN", "philippines": "PHP", "poland": "PLN", "portugal": "EUR",
	"qatar": "QAR", "romania": "RON", "russia": "RUB", "rwanda": "RWF",
	"saint kitts and nevis": "XCD", "saint lucia": "XCD", "saint vincent and the grenadines": "XCD",
	"samoa": "WST", "san marino": "EUR", "sao tome and principe": "STN", "saudi arabia": "SAR",
	"senegal": "XOF", "serbia": "RSD", "seychelles": "SCR", "sierra leone": "SLE",
	"singapore": "SGD", "slovakia": "EUR", "slovenia": "EUR", "solomon islands": "SBD",
	"somalia": "SOS", "south africa": "ZAR", "south korea": "KRW", "south sudan": "SSP",
	"spain": "EUR", "sri lanka": "LKR", "sudan": "SDG", "suriname": "SRD",
	"sweden": "SEK", "switzerland": "CHF", "syria": "SYP", "taiwan": "TWD",
	"tajikistan": "TJS", "tanzania": "TZS", "thailand": "THB", "timor-leste": "USD",
	"togo": "XOF", "tonga": "TOP", "trinidad and tobago": "TTD", "tunisia": "TND",
	"turkey": "TRY", "turkmenistan": "TMT", "tuvalu": "AUD", "uganda": "UGX",
	"ukraine": "UAH", "united arab emirates": "AED", "uae": "AED", "united kingdom": "GBP",
	"united states": "USD", "united states of america": "USD", "usa": "USD",
	"uruguay": "UYU", "uzbekistan": "UZS", "vanuatu": "VUV", "venezuela": "VES",
	"vietnam": "VND", "yemen": "YER", "zambia": "ZMW", "zimbabwe": "ZWL",
}

// EnsureCurrencyMaster inserts any supported currency that is missing. It is
// idempotent and never touches an existing row (rates and admin edits win).
func EnsureCurrencyMaster(ctx context.Context) error {
	coll := config.TruDB.Collection("currencies")
	now := time.Now().UTC()
	for _, c := range supportedCurrencies {
		_, err := coll.UpdateOne(ctx,
			bson.M{"name": c.Code},
			bson.M{"$setOnInsert": bson.M{
				"name":          c.Code,
				"symbol":        c.Symbol,
				"exchange_rate": 0,
				"display":       displayCurrencies[c.Code],
				"is_active":     true,
				"created_at":    now,
				"updated_at":    now,
			}},
			options.Update().SetUpsert(true),
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// EnsureCountryCurrencies inserts the country → ISO code map used by the
// survey budget picker. Existing rows are left alone so a manual correction
// survives a restart.
func EnsureCountryCurrencies(ctx context.Context) error {
	coll := config.TruDB.Collection("country_currencies")
	now := time.Now().UTC()
	for country, code := range countryCurrencies {
		_, err := coll.UpdateOne(ctx,
			bson.M{"country": country},
			bson.M{"$setOnInsert": bson.M{
				"country":       country,
				"currency_code": code,
				"created_at":    now,
				"updated_at":    now,
			}},
			options.Update().SetUpsert(true),
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// GetCountryCurrencyMap returns the stored country → currency map.
func GetCountryCurrencyMap(ctx context.Context) (map[string]string, error) {
	cur, err := config.TruDB.Collection("country_currencies").Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	out := make(map[string]string, len(countryCurrencies))
	for cur.Next(ctx) {
		var row struct {
			Country string `bson:"country"`
			Code    string `bson:"currency_code"`
		}
		if err := cur.Decode(&row); err != nil {
			continue
		}
		if row.Country != "" && row.Code != "" {
			out[row.Country] = row.Code
		}
	}
	return out, nil
}
