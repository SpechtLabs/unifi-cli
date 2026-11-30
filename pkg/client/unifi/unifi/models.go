package unifi

// modelNames maps the internal API's model codes to product names for common
// devices. The official API normally provides the readable name; this table
// only fills in when it does not.
var modelNames = map[string]string{
	"UDM":       "Dream Machine",
	"UDMPRO":    "UDM Pro",
	"UDMPROSE":  "UDM SE",
	"UDMPROMAX": "UDM Pro Max",
	"UDR":       "Dream Router",
	"UDRULT":    "UCG Ultra",
	"UCGMAX":    "UCG Max",
	"UXGPRO":    "UXG Pro",
	"UGW3":      "USG",
	"UGW4":      "USG Pro 4",
	"USMINI":    "USW Flex Mini",
	"USF5P":     "USW Flex",
	"USL8LP":    "USW Lite 8 PoE",
	"USL16LP":   "USW Lite 16 PoE",
	"USL16P":    "USW 16 PoE",
	"USL24":     "USW 24",
	"USL24P":    "USW 24 PoE",
	"USL48":     "USW 48",
	"USL48P":    "USW 48 PoE",
	"US8P60":    "US 8 60W",
	"US8P150":   "US 8 150W",
	"US24PRO":   "USW Pro 24 PoE",
	"US24PRO2":  "USW Pro 24",
	"US48PRO":   "USW Pro 48 PoE",
	"US48PRO2":  "USW Pro 48",
	"USAGGPRO":  "USW Pro Aggregation",
	"USXG":      "US 16 XG",
	"U7LT":      "UAP AC Lite",
	"U7LR":      "UAP AC LR",
	"U7PG2":     "UAP AC Pro",
	"U7NHD":     "UAP nanoHD",
	"UFLHD":     "UAP FlexHD",
	"UAL6":      "U6 Lite",
	"UALR6":     "U6 LR",
	"UAP6MP":    "U6 Pro",
	"UAPL6":     "U6+",
	"U6M":       "U6 Mesh",
	"U6ENT":     "U6 Enterprise",
	"U7PRO":     "U7 Pro",
	"U7PROMAX":  "U7 Pro Max",
}

// modelName returns the product name of a model code, or the code itself
// when it is not in the table.
func modelName(code string) string {
	if name, known := modelNames[code]; known {
		return name
	}

	return code
}
