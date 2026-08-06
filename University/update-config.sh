

echo "Updating all files to use centralized config..."

files=(
    "app/verify-email/VerifyEmailClient.tsx"
    "app/admin/page.tsx"
    "app/admin/users/page.tsx"
    "app/admin/redis/page.tsx"
    "app/admin/test-results/page.tsx"
    "app/admin/pending/page.tsx"
    "app/admin/psychometric/page.tsx"
    "app/admin/approved/page.tsx"
    "app/college-details/[name]/page.tsx"
    "app/admin/college/[name]/page.tsx"
    "app/user-dashboard/take-test/page.tsx"
    "app/user-dashboard/page.tsx"
    "app/user-dashboard/psychometric-result/page.tsx"
    "app/user-dashboard/psychometric/page.tsx"
    "app/user-dashboard/psychometric-test/page.tsx"
    "app/user-dashboard/test-results/TestResultsClient.tsx"
    "components/home/PieChartSection.tsx"
    "components/home/SearchModal.tsx"
)

count=0
for file in "${files[@]}"; do
    if [ -f "$file" ]; then

        if grep -q "from '@/lib/config'" "$file"; then
            echo " $file already updated"
        else

            if grep -q "const API_URL = process.env.NEXT_PUBLIC_GO_API_URL" "$file"; then

                sed -i "/const API_URL = process.env.NEXT_PUBLIC_GO_API_URL/d" "$file"
                

                last_import_line=$(grep -n "^import" "$file" | tail -1 | cut -d: -f1)
                if [ -n "$last_import_line" ]; then
                    sed -i "${last_import_line}a import { API_URL } from '@/lib/config';" "$file"
                    echo " Updated $file"
                    ((count++))
                fi
            else
                echo " $file doesn't have the expected API_URL declaration"
            fi
        fi
    else
        echo " $file not found"
    fi
done

echo ""
echo "======================================"
echo "Update complete!"
echo "Updated $count files"
echo "======================================"
echo ""
echo "Now when you change .env.local, all files will automatically use the new URL!"
echo ""
echo "To deploy with Cloudflare:"
echo "1. Update .env.local with your Cloudflare domain"
echo "2. Restart your Next.js app: pnpm dev"
echo ""
