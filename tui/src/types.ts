// JSON shapes emitted by `prompt-learning ... --json`.
// These mirror internal/store/store.go (Proposal, Event) and the CLI wrappers.

export type ProposalStatus = "pending" | "approved" | "applied" | "rejected"

export interface Proposal {
  id: number
  createdAt: string
  updatedAt: string
  status: ProposalStatus | string
  kind: "agents-md" | "skill" | string
  action: "create" | "modify" | string
  title: string
  rationale: string
  location?: string
  target: string
  diff: string
  baseSha256?: string
  approvedAt?: string
  appliedAt?: string
  rejectedAt?: string
  rejectReason?: string
  source?: string
}

export interface ProposalEvent {
  id: number
  proposalId: number
  at: string
  kind: string
  detail?: string
}

export interface ProposalDetail {
  proposal: Proposal
  events: ProposalEvent[]
}

export interface Counts {
  pending: number
  approved: number
  applied: number
  rejected: number
  db?: string
}
