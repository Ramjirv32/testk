import "server-only";
import {
  CopilotRuntime,
  OpenAIAdapter,
  copilotRuntimeNextJSAppRouterEndpoint,
} from "@copilotkit/runtime";
import OpenAI from "openai";
import { NextRequest } from "next/server";

export const runtime = "nodejs";

const handleCopilotRequest = async (req: NextRequest) => {
  const openai = new OpenAI({
    baseURL: process.env.OPENAI_BASE_URL || "http://localhost:20128/v1",
    apiKey: process.env.OPENAI_API_KEY || "dummy-omniroute-key",
  });

  const serviceAdapter = new OpenAIAdapter({
    openai,
    model: process.env.COPILOT_MODEL || "auto/best-coding",
  });

  const runtime = new CopilotRuntime();

  const { handleRequest } = copilotRuntimeNextJSAppRouterEndpoint({
    runtime,
    serviceAdapter,
    endpoint: "/api/copilotkit",
  });

  return handleRequest(req);
};

export const GET = handleCopilotRequest;
export const POST = handleCopilotRequest;
