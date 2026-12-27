import { accountDeletedSchema } from "@campusos/api-contracts";
import { z } from "zod";
import { authedHttp } from "../../lib/session";
export const exportData = () => authedHttp("/me/export", z.record(z.string(), z.unknown()));
export const deleteAccount = (password: string) => authedHttp("/me", accountDeletedSchema, { method: "DELETE", body: { password } });
