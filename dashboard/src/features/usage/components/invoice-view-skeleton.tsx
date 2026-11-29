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

import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { Region } from "@/common/components/route-skeletons";
import { Card, CardContent, CardHeader } from "@/common/components/ui/card";
import { Skeleton } from "@/common/components/ui/skeleton";

/**
 * Pending frame for `/i/$invoiceId/view`, `/usage/$invoiceId/view`, and
 * `/pending-invoice/$month/$year/view` (w3/149). Kept in a skeleton-only
 * module so the route code-splitter keeps `pendingComponent` out of the
 * page's lazy chunk (w3/066).
 */
export function InvoiceViewPageSkeleton() {
  return (
    <PageFrame
      pending="invoice-view"
      header={
        <PageHeader
          title={<Skeleton className="h-7 w-56" />}
          description={<Skeleton className="h-4 w-48" />}
          actions={<Skeleton className="h-8 w-28 rounded-md" />}
        />
      }
    >
      <Region name="charges">
        <Card>
          <CardHeader>
            <Skeleton className="h-5 w-36" />
            <Skeleton className="h-4 w-64" />
          </CardHeader>
          <CardContent className="space-y-4">
            <Skeleton className="h-8 w-28 rounded-md" />
            <div className="space-y-2">
              {Array.from({ length: 3 }, (_, index) => (
                <Skeleton key={index} className="h-11 w-full rounded-md" />
              ))}
            </div>
            <div className="space-y-2 border-t pt-4">
              <div className="flex items-baseline justify-between gap-4">
                <Skeleton className="h-5 w-32" />
                <Skeleton className="h-7 w-28" />
              </div>
            </div>
          </CardContent>
        </Card>
      </Region>
    </PageFrame>
  );
}
