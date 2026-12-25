// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

/** The Billing page, top to bottom, for a member who may view it; the page,
 *  its navigation and its loading frame draw this one list (w27/m1141). */
export const BILLING_SECTIONS = [
  "plan",
  "payment-method",
  "billing-email",
  "billing-info",
  "included-usage",
  "charges",
  "agent-model",
  "credit-balance",
  "invoice-history",
] as const;

export type BillingSectionId = (typeof BILLING_SECTIONS)[number];
