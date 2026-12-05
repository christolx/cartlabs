type NodeTone = "accent" | "accent-soft" | "authority";

type ArchitectureNodeData = {
  kind: string;
  title: string;
  detail: string;
  tone?: NodeTone;
};

type FlowStep =
  | { type: "node"; node: ArchitectureNodeData }
  | { type: "targets"; nodes: ArchitectureNodeData[] }
  | { type: "connector"; label: string };

type ArchitectureLaneData = {
  index: string;
  title: string;
  summary: string;
  flow: string;
  steps: FlowStep[];
  note?: string;
};

const node = (
  kind: string,
  title: string,
  detail: string,
  tone?: NodeTone,
): FlowStep => ({ type: "node", node: { kind, title, detail, tone } });

const connector = (label: string): FlowStep => ({ type: "connector", label });

const architectureLanes: ArchitectureLaneData[] = [
  {
    index: "01",
    title: "Request path",
    summary: "Browser traffic stays REST at platform edge.",
    flow: "request",
    steps: [
      node("Client", "Browser", "Same-origin app traffic"),
      connector("HTTP"),
      node("Web", "Next.js", "Generated TS + REST proxy"),
      connector("REST"),
      node("Core", "Go REST API", "Modules + authorization", "accent"),
    ],
  },
  {
    index: "02",
    title: "State plane",
    summary: "Commerce state and short-lived coordination.",
    flow: "dependency",
    steps: [
      node(
        "Core dependency",
        "Go REST API",
        "Queries, writes, visibility checks",
      ),
      connector("SQL + cache"),
      {
        type: "targets",
        nodes: [
          {
            kind: "Authority",
            title: "Catalog PostgreSQL",
            detail: "Orders, inventory, users, stores",
            tone: "authority",
          },
          {
            kind: "Coordination",
            title: "Redis",
            detail: "Cache, limits, short-lived state",
          },
        ],
      },
    ],
  },
  {
    index: "03",
    title: "Async delivery",
    summary: "Committed facts leave the request path safely.",
    flow: "async",
    steps: [
      node(
        "Commit boundary",
        "Transactional outbox",
        "Publishes after database commit",
      ),
      connector("publish"),
      node("Broker", "RabbitMQ", "Retries + dead-letter queues"),
      connector("consume"),
      node("Runtime", "Go worker", "Idempotent jobs and events"),
    ],
  },
  {
    index: "04",
    title: "Search boundary",
    summary: "Extracted retrieval, PostgreSQL visibility authority.",
    flow: "search",
    steps: [
      node("Caller", "Go REST API", "Filters final visible records"),
      connector("protobuf / gRPC"),
      node(
        "Independent service",
        "Search microservice",
        "Candidate retrieval + projection owner",
        "accent-soft",
      ),
      connector("projection"),
      node(
        "Read model",
        "Search PostgreSQL",
        "Text projection, not commerce authority",
      ),
    ],
    note: "Worker-published catalog events update the projection. If gRPC is unavailable, API falls back to PostgreSQL text search.",
  },
  {
    index: "05",
    title: "Payment callback",
    summary: "External behavior stays behind a signed interface.",
    flow: "payment",
    steps: [
      node(
        "Gateway simulator",
        "Mock payment",
        "Intent completion + retryable callback",
      ),
      connector("signed webhook"),
      node(
        "Verifier",
        "Go REST API",
        "Signature, amount, event dedupe",
        "accent",
      ),
    ],
  },
];

function ArchitectureNode({ kind, title, detail, tone }: ArchitectureNodeData) {
  return (
    <div
      className={`info-architecture-node${tone ? ` info-architecture-node--${tone}` : ""}`}
    >
      <span>{kind}</span>
      <strong>{title}</strong>
      <small>{detail}</small>
    </div>
  );
}

function ArchitectureConnector({ label }: { label: string }) {
  return (
    <span className="info-architecture-connector">
      <small>{label}</small>
      <b aria-hidden="true">→</b>
    </span>
  );
}

function FlowStepView({ step }: { step: FlowStep }) {
  if (step.type === "connector")
    return <ArchitectureConnector label={step.label} />;
  if (step.type === "targets")
    return (
      <div className="info-architecture-targets">
        {step.nodes.map((target) => (
          <ArchitectureNode key={target.title} {...target} />
        ))}
      </div>
    );
  return <ArchitectureNode {...step.node} />;
}

function ArchitectureLane({
  index,
  title,
  summary,
  flow,
  steps,
  note,
}: ArchitectureLaneData) {
  return (
    <div className="info-architecture-lane">
      <div className="info-architecture-lane-heading">
        <span className="info-architecture-lane-index">{index}</span>
        <div>
          <h4>{title}</h4>
          <p>{summary}</p>
        </div>
      </div>
      <div className="info-architecture-lane-body">
        <div
          className={`info-architecture-flow info-architecture-flow--${flow}`}
        >
          {steps.map((step, position) => (
            <FlowStepView key={position} step={step} />
          ))}
        </div>
        {note ? <p className="info-architecture-note">{note}</p> : null}
      </div>
    </div>
  );
}

/** The five runtime lanes of the About page architecture diagram. */
export function ArchitectureMap() {
  return (
    <div className="info-architecture-map">
      {architectureLanes.map((lane) => (
        <ArchitectureLane key={lane.index} {...lane} />
      ))}
    </div>
  );
}
