import type {
  PreviewWarning,
  ProcessorDetail,
  RemoteInputDetail,
  ResourceStatus,
} from "~/shared/resources/types";

export type SubscriptionKind = "remote" | "local" | "collection";

export interface SubscriptionItem {
  kind: SubscriptionKind;
  name: string;
  displayName?: string;
  title: string;
  label: string;
  status: ResourceStatus;
  format?: string;
  description?: string;
  createdAt?: string;
  updatedAt?: string;
  warning?: string;
  processorCount?: number;
  sourceRefs?: string[];
  inputCount?: number;
}

export interface SubscriptionDefinition {
  name: string;
  displayName?: string;
  kind: SubscriptionKind;
  format?: string;
  content?: string;
  createdAt?: string;
  updatedAt?: string;
  remote?: RemoteInputDetail;
  sourceRefs: string[];
  processors?: ProcessorDetail[];
  snapshotTTLSeconds?: number;
  meta?: Record<string, string>;
}

export type SubscriptionPreviewStatus = "added" | "modified" | "removed" | "unchanged";

export type SubscriptionPreviewInputStatus = "ok" | "empty" | "error";

export interface SubscriptionPreviewProbe {
  alive: boolean;
  durationMs?: number;
  method?: string;
  checkedAt?: string;
  errorCode?: string;
}

export interface SubscriptionPreviewInput {
  index: number;
  name: string;
  kind?: string;
  refName?: string;
  status: SubscriptionPreviewInputStatus;
  beforeCount: number;
  afterCount: number;
  error?: {
    code: string;
    message: string;
  };
}

export interface SubscriptionPreviewNode {
  name: string;
  type?: string;
  server?: string;
  port?: number;
  endpoint: string;
  probe?: SubscriptionPreviewProbe;
  raw?: Record<string, unknown>;
}

export interface NodeURIResult {
  uri: string;
  warnings: PreviewWarning[];
}

export interface NodeIPInfo {
  server: string;
  ip: string;
  ipVersion: 4 | 6;
  public: boolean;
  countryCode?: string;
  country?: string;
  continentCode?: string;
  continent?: string;
  asn?: string;
  asName?: string;
  asDomain?: string;
  source?: { name: string; url: string };
}

export type SubscriptionPreviewWarning = PreviewWarning;

export interface SubscriptionPreviewNodeDiff {
  runtimeId: string;
  status: SubscriptionPreviewStatus;
  inputIndex?: number;
  probe?: SubscriptionPreviewProbe;
  before?: SubscriptionPreviewNode;
  after?: SubscriptionPreviewNode;
  targetNames?: Record<string, string>;
}

export interface SubscriptionPreview {
  subscriptionName: string;
  format?: string;
  beforeCount: number;
  afterCount: number;
  statusCounts: Record<SubscriptionPreviewStatus, number>;
  inputs?: SubscriptionPreviewInput[];
  nodes: SubscriptionPreviewNodeDiff[];
  warnings: SubscriptionPreviewWarning[];
}

export interface SubscriptionTrafficItem {
  sourceName?: string;
  sourceUrl?: string;
  observedAt?: string;
  uploadBytes: number;
  downloadBytes: number;
  usedBytes: number;
  totalBytes?: number;
  remainingBytes?: number;
  expiresAt?: string;
  remainingDays?: number;
  resetDay?: number;
  appUrl?: string;
  planName?: string;
}

export interface SubscriptionTraffic {
  subscriptionName: string;
  kind: SubscriptionKind;
  format?: string;
  traffic?: SubscriptionTrafficItem;
}
