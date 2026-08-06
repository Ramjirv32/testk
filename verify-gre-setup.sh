#!/bin/bash

echo "╔════════════════════════════════════════════════════════════════╗"
echo "║     GRE Backend Setup Verification Script                     ║"
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

# Colors
GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Counter
PASSED=0
FAILED=0

check_server() {
  local url=$1
  local name=$2
  
  echo -n "Checking $name... "
  if curl -s "$url" > /dev/null 2>&1; then
    echo -e "${GREEN}✅ RUNNING${NC}"
    ((PASSED++))
  else
    echo -e "${RED}❌ NOT RUNNING${NC}"
    ((FAILED++))
  fi
}

check_database() {
  local name=$1
  local query=$2
  
  echo -n "Checking $name... "
  if PGPASSWORD='Ramji123' psql -U postgres -h localhost -d gre_main -c "$query" > /dev/null 2>&1; then
    echo -e "${GREEN}✅ OK${NC}"
    ((PASSED++))
  else
    echo -e "${RED}❌ FAILED${NC}"
    ((FAILED++))
  fi
}

# Servers
echo "🖥️  SERVERS"
echo "─────────────────────────────────────────────────────────────"
check_server "http://localhost:11000/health" "GRE Backend (11000)"
check_server "http://localhost:7000/health" "Go Backend (7000)"
echo ""

# Database
echo "🗄️  DATABASE"
echo "─────────────────────────────────────────────────────────────"
check_database "PostgreSQL Connection" "SELECT 1"
check_database "Questions Table" "SELECT COUNT(*) FROM questions"
check_database "Users Table" "SELECT 1 FROM users LIMIT 1"
check_database "Test Sessions Table" "SELECT 1 FROM test_sessions LIMIT 1"
check_database "All Tables Created" "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_count = 9"
echo ""

# Files
echo "📁 PROJECT FILES"
echo "─────────────────────────────────────────────────────────────"

files=(
  "/home/ramji/BrowserOS/ui-backend/gre-backend/.env"
  "/home/ramji/BrowserOS/ui-backend/gre-backend/package.json"
  "/home/ramji/BrowserOS/ui-backend/gre-backend/src/server.js"
  "/home/ramji/BrowserOS/ui-backend/gre-backend/src/app.js"
  "/home/ramji/BrowserOS/ui-backend/gre-backend/src/config/database.js"
)

for file in "${files[@]}"; do
  echo -n "Checking $(basename $file)... "
  if [ -f "$file" ]; then
    echo -e "${GREEN}✅ EXISTS${NC}"
    ((PASSED++))
  else
    echo -e "${RED}❌ MISSING${NC}"
    ((FAILED++))
  fi
done
echo ""

# Summary
echo "╔════════════════════════════════════════════════════════════════╗"
echo "║                    VERIFICATION SUMMARY                       ║"
echo "╠════════════════════════════════════════════════════════════════╣"
printf "║  Passed: ${GREEN}%-2d${NC}  Failed: ${RED}%-2d${NC}                                    ║\n" $PASSED $FAILED
echo "╚════════════════════════════════════════════════════════════════╝"
echo ""

if [ $FAILED -eq 0 ]; then
  echo -e "${GREEN}✅ ALL CHECKS PASSED - GRE BACKEND IS READY!${NC}"
  exit 0
else
  echo -e "${RED}❌ SOME CHECKS FAILED - PLEASE REVIEW${NC}"
  exit 1
fi
