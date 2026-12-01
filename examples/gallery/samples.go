package main

import (
	"slices"
	"strings"
)

type sample struct {
	kind, name, title, source string
}

// The Mermaid documentation corpus is the syntax reference for these samples.
// Each source is small enough to edit in the gallery without loading a fixture at runtime.
var samples = [...]sample{
	{"agentflow", "Agent flow", "Review a pull request", `agentflow-beta TB
  flow reviewer["Review Agent"]
    changes["Read the diff"]@{ shape: input }
    lint["Run linter"]@{ shape: tool }
    report["Summarize findings"]@{ shape: task }
    changes --> lint --> report
  end`},
	{"architecture", "Architecture", "Photo uploads", `architecture-beta
  group backend(cloud)[Photo service]
  service api(server)[Upload API] in backend
  service originals(disk)[Originals] in backend
  service index(database)[Photo index] in backend
  api:R -- L:originals
  api:B -- T:index`},
	{"block", "Block", "Reading room floor plan", `block
  columns 3
  entrance["Entrance"]:3
  shelves["Shelves"] desk["Help desk"] returns["Returns"]
  tables["Reading tables"]:2 quiet["Quiet room"]`},
	{"c4", "C4", "Library system context", `C4Context
  title Library system context
  Person(reader, "Reader")
  System(library, "Library portal", "Search and reserve books")
  System_Ext(mail, "Mail service")
  Rel(reader, library, "Reserves a book")
  Rel(library, mail, "Sends pickup reminder")`},
	{"class", "Class", "Library loans", `classDiagram
  class Member {
    +String libraryCard
  }
  class Loan {
    +Date dueOn
    +renew()
  }
  class BookCopy {
    +String barcode
  }
  Member "1" --> "0..*" Loan : borrows
  Loan "0..*" --> "1" BookCopy : tracks`},
	{"cynefin", "Cynefin", "Store operations", `cynefin-beta
  title Store operations
  complex
    "Trial a new service"
  complicated
    "Forecast holiday demand"
  clear
    "Restock shelves"
  chaotic
    "Handle a power outage"`},
	{"er", "Entity relationship", "Orders and items", `erDiagram
  CUSTOMER ||--o{ ORDER : places
  ORDER ||--|{ LINE_ITEM : contains
  PRODUCT ||--o{ LINE_ITEM : appears_in
  ORDER {
    int id PK
    date placed_on
  }
  LINE_ITEM {
    int quantity
  }`},
	{"eventmodeling", "Event modeling", "Add an item to a cart", `eventmodeling

  tf 01 ui CartUI
  tf 02 cmd AddItem { sku: string }
  tf 03 evt ItemAdded { sku: string }
  tf 04 rmo CartSummary ->> 03`},
	{"flowchart", "Flowchart", "Layered render pipeline", `flowchart TB
  subgraph input [Input Layer]
    direction LR
    source[Mermaid Source]
    parser[Syntax Parser]
    source --> parser
  end
  subgraph core [Render Pipeline]
    direction LR
    layout[Layout Solver]
    tokens[Theme Tokens]
    scene[Scene Graph]
    layout --> scene
    tokens --> scene
  end
  subgraph output [Output Backends]
    direction TB
    svg[SVG Exporter]
    canvas[MyGo Canvas]
  end
  input -->|AST| core
  core -->|Scene| output`},
	{"gantt", "Gantt", "Museum exhibit launch", `gantt
  title Museum exhibit launch
  dateFormat YYYY-MM-DD
  section Preparation
    Select objects :select, 2026-04-06, 5d
    Prepare labels :labels, after select, 4d
  section Install
    Set up exhibit :install, after labels, 3d
    Public opening :milestone, after install, 0d`},
	{"gitGraph", "Git graph", "Merge a release fix", `gitGraph
  commit id: "Start"
  branch fix
  checkout fix
  commit id: "Repair export"
  checkout main
  commit id: "Update notes"
  merge fix tag: "v1.1"`},
	{"info", "Info", "Engine version", `info showInfo
  accTitle: Pele engine version
  accDescr: Current Pele engine version`},
	{"ishikawa", "Ishikawa", "Blurry photo", `ishikawa-beta
  Blurry photo
  Process
    Shutter too slow
    Missed focus
  Operator
    Shaky hands
  Equipment
    Dirty lens
    Tripod loose`},
	{"journey", "Journey", "Pick up a library hold", `journey
  title Pick up a library hold
  section Find a book
    Search the catalog: 4: Reader
    Place a hold: 5: Reader
  section At the library
    Find the hold shelf: 3: Reader
    Check out the book: 5: Reader, Librarian`},
	{"kanban", "Kanban", "Release checklist", `kanban
  todo[To do]
    notes[Draft release notes]
    guide[Update install guide]
  progress[In progress]
    qa[Verify export on macOS]@{ assigned: 'Sam', priority: 'High' }
  done[Done]
    build[Publish release candidate]`},
	{"mindmap", "Mind map", "Plan the community garden", `mindmap
  garden((Community garden))
    Crops
      Herbs
      Tomatoes
    Water
      Rain barrel
      Drip hoses
    People
      Volunteers
      Weekend rota`},
	{"packet", "Packet", "UDP datagram header", `packet
  title UDP datagram header
  +16: "Source port"
  +16: "Destination port"
  +16: "Length"
  +16: "Checksum"
  +32: "Payload (first four bytes)"`},
	{"pie", "Pie chart", "Shelter adoptions", `pie showData title Shelter adoptions
  "Dogs": 48
  "Cats": 35
  "Rabbits": 12
  "Other animals": 5`},
	{"quadrantChart", "Quadrant chart", "Prioritize accessibility work", `quadrantChart
  title Accessibility backlog
  x-axis Low effort --> High effort
  y-axis Low impact --> High impact
  quadrant-1 Plan
  quadrant-2 Do first
  quadrant-3 Consider
  quadrant-4 Defer
  Contrast: [0.24, 0.81]
  Keyboard navigation: [0.74, 0.83]
  Focus labels: [0.31, 0.62]
  Custom icons: [0.76, 0.25]`},
	{"radar", "Radar chart", "Compare two bakeries", `radar-beta
  title Bakery comparison
  axis bread["Bread"], coffee["Coffee"]
  axis price["Value"], service["Service"]
  axis hours["Hours"]
  curve a["Oak Street"]{5, 3, 4, 5, 3}
  curve b["Baker Lane"]{4, 5, 3, 4, 5}
  max 5
  min 0`},
	{"railroad", "Railroad", "Parse a measurement", `railroad-ebnf-beta
  title "Measurement syntax"
  measure = sign? integer unit ;
  sign = "+" | "-" ;
  unit = "cm" | "m" ;`},
	{"requirement", "Requirement", "Backup retention", `requirementDiagram
  requirement daily_backup {
    id: 1
    text: Keep seven daily backups
    risk: high
    verifymethod: test
  }
  element backup_job {
    type: service
  }
  backup_job - satisfies -> daily_backup`},
	{"sankey", "Sankey", "Where the energy goes", `sankey

  Grid,Workshop,45
  Solar,Workshop,25
  Solar,Battery,15
  Workshop,Tools,36
  Workshop,Heating,34
  Battery,Lighting,15`},
	{"sequence", "Sequence", "Reserve a library book", `sequenceDiagram
  actor R as Reader
  participant P as Library portal
  participant C as Catalog
  R->>P: Reserve a copy
  P->>C: Place hold
  C-->>P: Hold confirmed
  P-->>R: Show pickup date`},
	{"state", "State", "Parcel delivery", `stateDiagram-v2
  [*] --> Packed
  Packed --> InTransit : Hand off
  InTransit --> Delivered : Confirm drop-off
  InTransit --> Retry : No answer
  Retry --> InTransit : Reschedule
  Delivered --> [*]`},
	{"swimlane", "Swimlane", "Review an invoice", `swimlane-beta LR
  subgraph purchasing [Purchasing]
    submit[Submit invoice]
    verify[Verify order]
  end
  subgraph accounting [Accounting]
    approve[Approve amount]
    pay[Send payment]
  end
  submit --> verify --> approve --> pay`},
	{"timeline", "Timeline", "Restore a wetland", `timeline
  title Wetland restoration
  2023 : Map habitats : Remove debris
  2024 : Restore water channels
  2025 : Plant native reeds
  2026 : Monitor returning birds`},
	{"treemap", "Treemap", "Archive storage by project", `treemap-beta
  "Photo archive"
    "Originals": 42
    "Exports": 18
  "Field records"
    "Audio": 24
    "Transcripts": 8
    "Maps": 8`},
	{"treeView", "Tree view", "Photo archive folders", `treeView-beta
  photos/
    originals/
      river.raw
      garden.raw
    exports/
      river.jpg
  catalog.csv`},
	{"usecase", "Use case", "Manage library holds", `usecase-beta
  direction LR
  actor Reader
  systemBoundary "Library portal"
    Reserve("Reserve a book")
    Cancel("Cancel a hold")
  end
  Reader --> Reserve
  Reader --> Cancel`},
	{"venn", "Venn", "After-school clubs", `venn-beta
  title After-school clubs
  set Art["Art"]:18
  set Robotics["Robotics"]:14
  union Art,Robotics["Both clubs"]:5`},
	{"wardley", "Wardley map", "Neighborhood bakery", `wardley-beta
  title Neighborhood bakery
  anchor Customer [0.96, 0.55]
  component Fresh bread [0.78, 0.56]
  component Starter [0.55, 0.32]
  component Oven [0.48, 0.73]
  component Electricity [0.19, 0.87]
  Customer -> Fresh bread
  Fresh bread -> Starter
  Fresh bread -> Oven
  Oven -> Electricity
  evolve Starter 0.54`},
	{"xychart", "XY chart", "Track quarterly ridership", `xychart
  title "Quarterly ridership"
  x-axis [Q1, Q2, Q3, Q4]
  y-axis "Thousands of rides" 0 --> 100
  bar [48, 63, 79, 85]
  line [50, 60, 70, 80]`},
}

func matchingSamples(query string) []int {
	query = strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(query)
	var matches []int
	for i, s := range samples {
		if strings.EqualFold(s.kind, query) || strings.EqualFold(s.name, query) {
			// A type name takes priority over incidental matches in a sample title.
			matches = append([]int{i}, matches...)
			continue
		}
		haystack := strings.ToLower(s.kind + " " + s.name + " " + s.title)
		if !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(haystack, word) }) {
			matches = append(matches, i)
		}
	}
	return matches
}
