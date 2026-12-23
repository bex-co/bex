import { describe, expect, it } from "vitest";
import { accountDeletionConfirmation } from "@/features/auth/lib/account-deletion";
import { goStringConstant } from "@/test/go-source";

// The card and the self-host exit send this phrase, and bex-api refuses any
// other with ACCOUNT_DELETION_CONFIRMATION, so a change on one side alone
// would make every deletion fail.
describe("accountDeletionConfirmation", () => {
  it("is the phrase bex-api checks", () => {
    expect(accountDeletionConfirmation).toBe(
      goStringConstant(
        "lego/backend/internal/accounts/service.go",
        "Confirmation",
      ),
    );
  });
});
