import type { Parameter } from "~/shared/parameters/model";

export interface ShareItem {
  id: string;
  title: string;
  name?: string;
  targetKind?: "file" | "subscription";
  targetType?: string;
  targetName: string;
  targetFormat?: string;
  validFrom?: string;
  validUntil?: string;
  ageRecipient?: string;
  args?: Parameter<string>[];
  createdAt?: string;
  updatedAt?: string;
  status: "valid" | "upcoming" | "expired";
  publicUrl: string;
  formatFilenames?: Record<string, string>;
}

export interface ShareTarget {
  kind: "file" | "subscription";
  name: string;
}
