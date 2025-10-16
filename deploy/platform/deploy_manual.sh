#!/bin/bash

# Platform 数据库手工部署脚本
# 用于自有数据库环境的手工部署

set -euo pipefail  # 更严格的错误处理

# 配置参数
readonly DB_HOST="${DB_HOST:-localhost}"
readonly DB_PORT="${DB_PORT:-5432}"
readonly DB_NAME="${DB_NAME:-ai_platform}"
readonly DB_USER="${DB_USER:-postgres}"
readonly DB_PASSWORD="${DB_PASSWORD:-}"
readonly MAX_RETRIES="${MAX_RETRIES:-2}"
readonly CONNECTION_TIMEOUT="${CONNECTION_TIMEOUT:-10}"

# 颜色输出
readonly RED='\033[0;31m'
readonly GREEN='\033[0;32m'
readonly YELLOW='\033[1;33m'
readonly BLUE='\033[0;34m'
readonly NC='\033[0m' # No Color

# 全局变量
declare -a FAILED_FILES=()
declare -i SUCCESS_COUNT=0
declare -i TOTAL_COUNT=0

# 日志函数
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1" >&2
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1" >&2
}

log_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1" >&2
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1" >&2
}

log_debug() {
    if [[ "${DEBUG:-false}" == "true" ]]; then
        echo -e "${YELLOW}[DEBUG]${NC} $1" >&2
    fi
}

# 清理函数
cleanup() {
    # 清理环境变量中的密码
    unset PGPASSWORD
    log_debug "清理完成"
}

# 设置信号处理
trap cleanup EXIT

# 检查依赖
check_dependencies() {
    log_info "检查依赖..."

    local missing_deps=()

    if ! command -v psql &> /dev/null; then
        missing_deps+=("PostgreSQL客户端 (psql)")
    fi

    if [[ ${#missing_deps[@]} -gt 0 ]]; then
        log_error "缺少以下依赖:"
        for dep in "${missing_deps[@]}"; do
            log_error "  - $dep"
        done
        exit 1
    fi

    log_success "依赖检查通过"
}

# 设置数据库连接
setup_db_connection() {
    if [[ -n "$DB_PASSWORD" ]]; then
        export PGPASSWORD="$DB_PASSWORD"
    fi

    # 设置连接超时
    export PGCONNECT_TIMEOUT="$CONNECTION_TIMEOUT"
}

# 测试数据库连接
test_connection() {
    log_info "测试数据库连接..."

    setup_db_connection

    local test_query="SELECT 1 as test_connection;"
    if ! psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" \
              -c "$test_query" -q -t &> /dev/null; then
        log_error "无法连接到数据库 $DB_HOST:$DB_PORT/$DB_NAME"
        log_error "请检查数据库连接参数和权限"
        log_error "用户: $DB_USER"
        exit 1
    fi

    log_success "数据库连接成功"
}

# 执行SQL文件（改进版本）
execute_sql_file() {
    local file_path="$1"
    local description="$2"
    local retry_count="${3:-0}"

    if [[ ! -f "$file_path" ]]; then
        log_error "SQL文件不存在: $file_path"
        return 1
    fi

    # 检查文件是否为空
    if [[ ! -s "$file_path" ]]; then
        log_warning "跳过空文件: $description"
        return 0
    fi

    local log_prefix=""
    if [[ $retry_count -gt 0 ]]; then
        log_prefix="[重试 $retry_count] "
    fi

    log_info "${log_prefix}执行: $description"
    log_debug "文件: $file_path"

    # 使用更详细的错误处理
    local output
    if output=$(psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" \
                     -f "$file_path" -v ON_ERROR_STOP=1 2>&1); then
        log_success "执行成功: $description"
        return 0
    else
        log_error "执行失败: $description"
        if [[ "${DEBUG:-false}" == "true" ]]; then
            log_debug "错误详情: $output"
        fi
        return 1
    fi
}

# 获取目录中的SQL文件列表（改进版本）
get_sql_files() {
    local dir="$1"
    if [[ ! -d "$dir" ]]; then
        return 1
    fi

    # 使用更安全的文件查找
    find "$dir" -name "*.sql" -type f -print0 | sort -z | tr '\0' '\n'
}

# 通用文件部署函数
deploy_files() {
    local dir="$1"
    local description="$2"
    local enable_retry="${3:-false}"

    log_info "开始部署${description}..."

    # 获取文件列表
    local files
    if ! files=($(get_sql_files "$dir")); then
        log_warning "未找到${description}文件"
        return 0
    fi

    if [[ ${#files[@]} -eq 0 ]]; then
        log_warning "未找到${description}文件"
        return 0
    fi

    local failed_files=()
    local success_count=0
    local total_count=${#files[@]}

    # 第一轮执行
    log_info "第一轮执行 $description 文件..."
    for file in "${files[@]}"; do
        local filename=$(basename "$file")
        local file_description="$description: $filename"

        if execute_sql_file "$file" "$file_description"; then
            ((success_count+=1))
        else
            failed_files+=("$file")
        fi
    done

    log_info "第一轮执行完成: $success_count/$total_count 成功"

    # 重试机制（仅对schema启用）
    if [[ "$enable_retry" == "true" && ${#failed_files[@]} -gt 0 ]]; then
        log_info "开始重试失败的 $description 文件..."

        local retry_count=0
        while [[ ${#failed_files[@]} -gt 0 && $retry_count -lt $MAX_RETRIES ]]; do
            ((retry_count+=1))
            log_info "第 $((retry_count + 1)) 轮重试..."

            local still_failed=()
            for file in "${failed_files[@]}"; do
                local filename=$(basename "$file")
                local file_description="${description}重试: $filename"

                if execute_sql_file "$file" "$file_description" "$retry_count"; then
                    ((success_count+=1))
                    log_success "重试成功: $filename"
                else
                    still_failed+=("$file")
                fi
            done

            failed_files=("${still_failed[@]}")

            if [[ ${#failed_files[@]} -gt 0 ]]; then
                log_warning "第 $((retry_count + 1)) 轮重试后仍有 ${#failed_files[@]} 个文件失败"
            fi
        done

        # 报告最终结果
        if [[ ${#failed_files[@]} -gt 0 ]]; then
            log_error "以下 $description 文件执行失败:"
            for file in "${failed_files[@]}"; do
                log_error "  - $(basename "$file")"
            done
            log_error "请检查这些文件的SQL语法和依赖关系"
        fi
    fi

    log_success "${description}部署完成: $success_count/$total_count 成功"
    return 0
}

# 部署Schema（使用通用函数）
deploy_schema() {
    deploy_files "schema" "表结构" true
}

# 部署初始化数据（使用通用函数）
deploy_init_data() {
    deploy_files "init" "初始化数据" false
}

# 部署测试数据（使用通用函数）
deploy_test_data() {
    if [[ "${DEPLOY_TEST_DATA:-false}" == "true" ]]; then
        deploy_files "testdata" "测试数据" false
    else
        log_info "跳过测试数据部署（设置 DEPLOY_TEST_DATA=true 来启用）"
    fi
}

# 验证部署（改进版本）
verify_deployment() {
    log_info "验证部署结果..."

    # 检查关键表是否存在
    local tables=(
        "users"
        "organizations"
        "projects"
        "quota"
        "images"
        "models"
        "dataset"
        "jobs"
        "infer_serving"
    )

    local existing_tables=0
    local total_tables=${#tables[@]}
    local missing_tables=()

    for table in "${tables[@]}"; do
        local query="SELECT COUNT(*) FROM information_schema.tables WHERE table_name = '$table' AND table_schema = 'public';"
        local count
        count=$(psql -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" \
                     -t -c "$query" 2>/dev/null | tr -d ' \n' || echo "0")

        if [[ "$count" == "1" ]]; then
            log_success "表 $table 存在"
            ((existing_tables+=1))
        else
            log_warning "表 $table 不存在或无法访问"
            missing_tables+=("$table")
        fi
    done

    log_success "部署验证完成: $existing_tables/$total_tables 个关键表存在"

    if [[ ${#missing_tables[@]} -gt 0 ]]; then
        log_warning "缺失的表: ${missing_tables[*]}"
    fi
}

# 显示帮助信息
show_help() {
    cat << EOF
Platform 数据库手工部署脚本

用法: $0 [选项]

选项:
  -h, --help              显示帮助信息
  --schema-only           仅部署表结构
  --init-only             仅部署初始化数据
  --test-data             包含测试数据部署
  --skip-verify           跳过部署验证
  --debug                 启用调试模式

环境变量:
  DB_HOST                 数据库主机 (默认: localhost)
  DB_PORT                 数据库端口 (默认: 5432)
  DB_NAME                 数据库名称 (默认: ai_platform)
  DB_USER                 数据库用户 (默认: postgres)
  DB_PASSWORD             数据库密码
  DEPLOY_TEST_DATA        是否部署测试数据 (默认: false)
  MAX_RETRIES             最大重试次数 (默认: 2)
  CONNECTION_TIMEOUT      连接超时时间(秒) (默认: 10)
  DEBUG                   启用调试模式 (默认: false)

示例:
  # 基本部署
  $0

  # 指定数据库连接参数
  DB_HOST=192.168.1.100 DB_NAME=ai_platform $0

  # 仅部署表结构
  $0 --schema-only

  # 包含测试数据
  DEPLOY_TEST_DATA=true $0

  # 启用调试模式
  DEBUG=true $0

特性:
  - 自动按文件名排序执行SQL文件
  - Schema部署失败时自动重试
  - 详细的执行日志和统计信息
  - 更严格的错误处理
  - 连接超时控制
  - 调试模式支持
EOF
}

# 主函数
main() {
    local schema_only=false
    local init_only=false
    local skip_verify=false

    # 解析命令行参数
    while [[ $# -gt 0 ]]; do
        case $1 in
            -h|--help)
                show_help
                exit 0
                ;;
            --schema-only)
                schema_only=true
                shift
                ;;
            --init-only)
                init_only=true
                shift
                ;;
            --test-data)
                DEPLOY_TEST_DATA=true
                shift
                ;;
            --skip-verify)
                skip_verify=true
                shift
                ;;
            --debug)
                DEBUG=true
                shift
                ;;
            *)
                log_error "未知参数: $1"
                show_help
                exit 1
                ;;
        esac
    done

    log_info "开始 Platform 数据库手工部署"
    log_info "数据库: $DB_HOST:$DB_PORT/$DB_NAME"
    log_info "用户: $DB_USER"
    log_info "最大重试次数: $MAX_RETRIES"
    log_info "连接超时: ${CONNECTION_TIMEOUT}秒"

    # 检查依赖和连接
    check_dependencies
    test_connection

    # 执行部署
    if [[ "$schema_only" == "true" ]]; then
        deploy_schema
    elif [[ "$init_only" == "true" ]]; then
        deploy_init_data
    else
        deploy_schema
        deploy_init_data
        deploy_test_data
    fi

    # 验证部署
    if [[ "$skip_verify" == "false" ]]; then
        verify_deployment
    fi

    log_success "Platform 数据库部署完成！"
}

# 执行主函数
main "$@"