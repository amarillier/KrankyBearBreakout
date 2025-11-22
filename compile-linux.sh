#!/bin/bash

set -e  # Exit on error

echo "KrankyBear Breakout - Linux Compile Script"
echo "========================================="
echo ""

# Create bin directory if it doesn't exist
if [ ! -d "bin" ]
then
    echo "creating bin directory"
    mkdir -p bin
fi

# cleanup any existing binaries
rm -f bin/breakout*

# Check if Go is installed
if ! command -v go &> /dev/null
then
    echo "Error: Go is not installed. Please install Go 1.21 or later."
    # exit 1
    ./install-go.sh
    ./install-fyne.sh
fi

# Function to detect Linux distribution
detect_distro() {
    if [ -f /etc/os-release ]
	then
        . /etc/os-release
        echo "$ID"
    elif [ -f /etc/debian_version ]
	then
        echo "debian"
    elif [ -f /etc/redhat-release ]
    then
        echo "rhel"
    else
        echo "unknown"
    fi
}

# Function to check if a package is installed (Debian/Ubuntu)
check_package_deb() {
    dpkg -l | grep -q "^ii  $1 " 2>/dev/null
}

# Function to check if a package is installed (Fedora/RHEL)
check_package_rpm() {
    rpm -q "$1" >/dev/null 2>&1
}

# Function to install missing dependencies
install_dependencies() {
    local distro=$(detect_distro)
    local missing_packages=()
    local dev_packages=()
    local cross_packages=()
    
    echo ""
    echo "Checking for required dependencies..."
    
    case "$distro" in
        ubuntu|debian)
            # Runtime dependencies
            if ! check_package_deb libasound2
            then
                missing_packages+=(libasound2)
            fi
            if ! check_package_deb libgl1-mesa-glx
            then
                missing_packages+=(libgl1-mesa-glx)
            fi
            if ! check_package_deb libx11-6
            then
                missing_packages+=(libx11-6)
            fi
            
            # Development dependencies
            if ! check_package_deb build-essential
            then
                dev_packages+=(build-essential)
            fi
            if ! check_package_deb pkg-config
            then
                dev_packages+=(pkg-config)
            fi
            if ! check_package_deb libasound2-dev
            then
                dev_packages+=(libasound2-dev)
            fi
            if ! check_package_deb libgl1-mesa-dev
            then
                dev_packages+=(libgl1-mesa-dev)
            fi
            if ! check_package_deb libx11-dev
            then
                dev_packages+=(libx11-dev)
            fi
            
            # Cross-compilation dependencies for ARM64
            if ! check_package_deb gcc-aarch64-linux-gnu
            then
                cross_packages+=(gcc-aarch64-linux-gnu)
            fi
            
            if [ ${#missing_packages[@]} -gt 0 ] || [ ${#dev_packages[@]} -gt 0 ] || [ ${#cross_packages[@]} -gt 0 ]
            then
                echo "Installing missing dependencies..."
                if [ ${#missing_packages[@]} -gt 0 ]
                then
                    echo "  Runtime packages: ${missing_packages[*]}"
                fi
                if [ ${#dev_packages[@]} -gt 0 ]
                then
                    echo "  Development packages: ${dev_packages[*]}"
                fi
                if [ ${#cross_packages[@]} -gt 0 ]
                then
                    echo "  Cross-compilation packages: ${cross_packages[*]}"
                fi
                sudo apt-get update
                sudo apt-get install -y "${missing_packages[@]}" "${dev_packages[@]}" "${cross_packages[@]}"
            else
                echo "✓ All required dependencies are installed"
            fi
            ;;
        fedora|rhel|centos)
            # Runtime dependencies
            if ! check_package_rpm alsa-lib
            then
                missing_packages+=(alsa-lib)
            fi
            if ! check_package_rpm mesa-libGL
            then
                missing_packages+=(mesa-libGL)
            fi
            if ! check_package_rpm libX11
            then
                missing_packages+=(libX11)
            fi
            
            # Development dependencies
            if ! check_package_rpm gcc
            then
                dev_packages+=(gcc)
            fi
            if ! check_package_rpm pkg-config
            then
                dev_packages+=(pkg-config)
            fi
                if ! check_package_rpm alsa-lib-devel
            then
                dev_packages+=(alsa-lib-devel)
            fi
            if ! check_package_rpm mesa-libGL-devel
            then
                dev_packages+=(mesa-libGL-devel)
            fi
            if ! check_package_rpm libX11-devel
            then
                dev_packages+=(libX11-devel)
            fi
            
            # Cross-compilation dependencies for ARM64
            if ! check_package_rpm gcc-aarch64-linux-gnu
            then
                cross_packages+=(gcc-aarch64-linux-gnu)
            fi
            
            if [ ${#missing_packages[@]} -gt 0 ] || [ ${#dev_packages[@]} -gt 0 ] || [ ${#cross_packages[@]} -gt 0 ]
            then
                echo "Installing missing dependencies..."
                if [ ${#missing_packages[@]} -gt 0 ]
                then
                    echo "  Runtime packages: ${missing_packages[*]}"
                fi
                if [ ${#dev_packages[@]} -gt 0 ]
                then
                    echo "  Development packages: ${dev_packages[*]}"
                fi
                if [ ${#cross_packages[@]} -gt 0 ]
                then
                    echo "  Cross-compilation packages: ${cross_packages[*]}"
                fi
                if command -v dnf >/dev/null 2>&1
                then
                    sudo dnf install -y "${missing_packages[@]}" "${dev_packages[@]}" "${cross_packages[@]}"
                else
                    sudo yum install -y "${missing_packages[@]}" "${dev_packages[@]}" "${cross_packages[@]}"
                fi
            else
                echo "✓ All required dependencies are installed"
            fi
            ;;
        *)
            echo "Warning: Unknown Linux distribution. Cannot auto-install dependencies."
            echo "Please install manually:"
            echo "  Ubuntu/Debian: sudo apt-get install -y libasound2 libgl1-mesa-glx libx11-6 build-essential pkg-config libasound2-dev libgl1-mesa-dev libx11-dev"
            echo "  Fedora/RHEL:   sudo dnf install -y alsa-lib mesa-libGL libX11 gcc pkg-config alsa-lib-devel mesa-libGL-devel libX11-devel"
            ;;
    esac
}

# Check and install dependencies before building
install_dependencies

# fast update fyne before compile
go get fyne.io/fyne/v2@latest # or a specific version like @v2.4.0
go mod tidy
go mod vendor

# Build for AMD64
echo ""
echo "Building for Linux AMD64..."
AMD64_SUCCESS=false
set +e  # Temporarily disable exit-on-error to check build status
GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go build -ldflags="-s -w" -trimpath -o bin/breakout-linux-amd64
AMD64_BUILD_EXIT=$?
set -e  # Re-enable exit-on-error
if [ $AMD64_BUILD_EXIT -eq 0 ]
then
    echo "✓ Linux AMD64 build successful"
    AMD64_SUCCESS=true
else
    echo "✗ Linux AMD64 build failed"
    AMD64_SUCCESS=false
fi

# Build for ARM64 (non-fatal - script continues even if this fails)
echo ""
echo "Building for Linux ARM64..."
ARM64_SUCCESS=false
# Check if cross-compiler is available
if command -v aarch64-linux-gnu-gcc >/dev/null 2>&1
then
    # Temporarily disable exit-on-error for ARM64 build
    set +e
    CC=aarch64-linux-gnu-gcc GOOS=linux GOARCH=arm64 CGO_ENABLED=1 go build -ldflags="-s -w" -trimpath -o bin/breakout-linux-arm64 2>&1
    ARM64_BUILD_EXIT=$?
    set -e  # Re-enable exit-on-error
    if [ $ARM64_BUILD_EXIT -eq 0 ]
    then
        echo "✓ Linux ARM64 build successful"
        ARM64_SUCCESS=true
    else
        echo "✗ Linux ARM64 build failed (non-fatal, continuing...)"
        ARM64_SUCCESS=false
    fi
else
    echo "⚠ Cross-compiler (gcc-aarch64-linux-gnu) not found. Skipping ARM64 build."
    echo "  Install with: sudo apt-get install -y gcc-aarch64-linux-gnu"
fi

echo ""
echo "Done. Binaries:"
ls -lh bin/breakout-linux-* 2>/dev/null || echo "  (no binaries found)"

# Exit with error only if AMD64 build failed (ARM64 failure is non-fatal)
if [ "$AMD64_SUCCESS" = false ]
then
    echo ""
    echo "✗ Build failed: AMD64 build did not succeed"
    exit 1
elif [ "$ARM64_SUCCESS" = false ] && command -v aarch64-linux-gnu-gcc >/dev/null 2>&1
then
    echo ""
    echo "⚠ Warning: ARM64 build failed, but AMD64 build succeeded. Continuing..."
fi

# Copy amd64 to current directory for easy testing (if it exists)
if [ -f bin/breakout-linux-amd64 ]
then
    cp bin/breakout-linux-amd64 ./breakout-linux
fi

# Verify runtime dependencies after build
if command -v ldd >/dev/null 2>&1
then
    echo ""
    echo "Verifying runtime dependencies (ldd)..."
    if [ -f bin/breakout-linux-amd64 ]
    then
        echo "AMD64 binary:"
        ldd bin/breakout-linux-amd64 | grep -E "libasound|libGL|libX11" || true
    fi
    # Note: ldd won't work on ARM64 binary when running on x86_64
fi

echo ""
echo "Runtime requirements (not bundled):"
echo "- ALSA library (libasound2) for sound playback"
echo "- OpenGL/X11 libs for Fyne (typically present on desktop distros)"
echo ""
echo "If dependencies are missing, they will be automatically installed."
echo "Manual install commands (for reference):"
echo "  Ubuntu/Debian: sudo apt-get install -y libasound2 libgl1-mesa-glx libx11-6"
echo "  Ubuntu/Debian: sudo apt-get install -y build-essential pkg-config libasound2-dev libgl1-mesa-dev libx11-dev"
echo "  Ubuntu/Debian: sudo apt-get install -y gcc-aarch64-linux-gnu (for ARM64 cross-compilation)"
echo "  Fedora/RHEL:   sudo dnf install -y alsa-lib mesa-libGL libX11"
echo "  Fedora/RHEL:   sudo dnf install -y gcc pkg-config alsa-lib-devel mesa-libGL-devel libX11-devel"
echo "  Fedora/RHEL:   sudo dnf install -y gcc-aarch64-linux-gnu (for ARM64 cross-compilation)"

# "Now this is not the end. It is not even the beginning of the end. But it is, perhaps, the end of the beginning." Winston Churchill, November 10, 1942
