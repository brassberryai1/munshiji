package main

// 1.139: har TDL expression ki jaanch, bhejne se pehle.
//
// Tally ki apni TDL Reference ("Symbols and Prefixes") do hi cheezein kehti
// hai:
//
//	$  -> kisi object ke Method ki value
//	$$ -> kisi Function ko call karna
//
// Hamare group wale request me fields `$$Name` aur `$$_PrimaryGroup` likhe the,
// jo Tally ke liye "Name naam ka function chalao" hote hain - aur aisa koi
// function nahi hota. Wo galti tool ke generator se aayi thi (wo apne text
// fields par $$ lagata hai). Isliye ab har request par ye jaanch chalti hai:
// $$ ke baad sirf jaana-pehchana function, aur $ ke baad kabhi function ka naam
// nahi (wahan ek hi $ chahiye).

import "strings"

// tdlFunctions: TallyPrime ke wo functions jo humare requests me aate hain ya
// aage aa sakte hain. Ye list band hai - naya function yahan add karne se
// pehle TDL Reference me dekh lena.
var tdlFunctions = map[string]bool{
	// Tally ke function, jo tool ki config aur TDL Reference me mile
	"SysName": true, "SysInfo": true, "SysVersion": true,
	"IsEmpty": true, "IsEqual": true, "IsNotEqual": true,
	"IsDr": true, "IsCr": true, "IsDebit": true, "IsCredit": true,
	"IsNegative": true, "IsPositive": true, "IsZero": true,
	"IsInwards": true, "IsOutwards": true, "IsAggregate": true,
	"String": true, "StringLength": true, "StringPart": true,
	"StringFindAndReplace": true, "StringTrim": true, "StringRemWord": true,
	"StringWord": true, "Upper": true, "Lower": true, "Sprintf": true,
	"Number": true, "NumValue": true, "Value": true, "Round": true,
	"RoundUp": true, "RoundDown": true, "Abs": true, "Max": true, "Min": true,
	"FullList": true, "CollectionList": true,
	"Date": true, "MachineDate": true, "MachineTime": true,
	"YearOfDate": true, "MonthOfDate": true, "DayOfDate": true,
	"StrByCharCode": true, "PyrlYYYYMMDDFormat": true,
	"ExecuteFunction": true, "FileExists": true, "LocaleString": true,
}

// auditTDL: request me har $ ya $$ wala token nikaal kar dekhta hai ki wo
// method hai ya function, aur jo likha hai wo usi ka hai.
func auditTDL(req string) []string {
	var problems []string
	seen := map[string]bool{}
	for i := 0; i+1 < len(req); i++ {
		if req[i] != '$' {
			continue
		}
		dbl := req[i+1] == '$'
		start := i
		if dbl {
			start = i + 2
		} else {
			start = i + 1
		}
		j := start
		for j < len(req) && (isTDLNameChar(req[j])) {
			j++
		}
		if j == start {
			continue
		}
		name := req[start:j]
		key := name
		if dbl {
			key = "$$" + name
		} else {
			key = "$" + name
		}
		if seen[key] {
			i = j - 1
			continue
		}
		seen[key] = true
		switch {
		case dbl && !tdlFunctions[name]:
			problems = append(problems, "$$"+name+" is not a TDL function: a method takes one $, so this should be $"+name)
		case !dbl && tdlFunctions[name]:
			problems = append(problems, "$"+name+" is a TDL function, which needs two $: $$"+name)
		}
		i = j - 1
	}
	return problems
}

func isTDLNameChar(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// tdlSetFields: request ke saare <SET>...</SET> — sirf unhi par upar wali
// jaanch ka asar nahi, ye test ke liye hai ki field me kya likha ja raha hai.
func tdlSetFields(req string) []string {
	var out []string
	for {
		i := strings.Index(req, "<SET>")
		if i < 0 {
			break
		}
		rest := req[i+len("<SET>"):]
		k := strings.Index(rest, "</SET>")
		if k < 0 {
			break
		}
		out = append(out, rest[:k])
		req = rest[k+len("</SET>"):]
	}
	return out
}
